package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"wallet-api/internal/domain"
	"wallet-api/internal/idgen"
)

type PostgresWalletRepository struct {
	pool *pgxpool.Pool
}

var _ WalletRepository = (*PostgresWalletRepository)(nil)

func NewPostgresWalletRepository(pool *pgxpool.Pool) *PostgresWalletRepository {
	return &PostgresWalletRepository{pool: pool}
}

func (r *PostgresWalletRepository) Create(ctx context.Context, owner string) (*domain.Wallet, error) {
	w := domain.Wallet{ID: idgen.New(), Owner: owner}
	err := r.pool.QueryRow(ctx,
		`INSERT INTO wallets (id, owner) VALUES ($1, $2) RETURNING balance, created_at`,
		w.ID, owner,
	).Scan(&w.Balance, &w.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert wallet: %w", err)
	}
	w.CreatedAt = w.CreatedAt.UTC()
	return &w, nil
}

func (r *PostgresWalletRepository) GetByID(ctx context.Context, id string) (*domain.Wallet, error) {
	if !idgen.Valid(id) {
		return nil, domain.ErrWalletNotFound
	}
	return getWallet(ctx, r.pool, id, false)
}

func (r *PostgresWalletRepository) List(ctx context.Context) ([]*domain.Wallet, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, owner, balance, created_at FROM wallets ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("list wallets: %w", err)
	}
	defer rows.Close()

	var result []*domain.Wallet
	for rows.Next() {
		var w domain.Wallet
		if err := rows.Scan(&w.ID, &w.Owner, &w.Balance, &w.CreatedAt); err != nil {
			return nil, err
		}
		w.CreatedAt = w.CreatedAt.UTC()
		result = append(result, &w)
	}
	return result, rows.Err()
}

func (r *PostgresWalletRepository) ApplyOperation(ctx context.Context, walletID string, delta int64, opType domain.OperationType) (*domain.Wallet, *domain.Operation, error) {
	if !idgen.Valid(walletID) {
		return nil, nil, domain.ErrWalletNotFound
	}

	var (
		wallet *domain.Wallet
		op     *domain.Operation
	)
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {

		w := domain.Wallet{ID: walletID}
		err := tx.QueryRow(ctx,
			`UPDATE wallets SET balance = balance + $2
			 WHERE id = $1 AND balance + $2 >= 0
			 RETURNING owner, balance, created_at`,
			walletID, delta,
		).Scan(&w.Owner, &w.Balance, &w.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			if _, err := getWallet(ctx, tx, walletID, false); err != nil {
				return err
			}
			return domain.ErrInsufficientFunds
		}
		if err != nil {
			return fmt.Errorf("update balance: %w", err)
		}
		w.CreatedAt = w.CreatedAt.UTC()

		o, err := insertOperation(ctx, tx, walletID, opType, delta, w.Balance, "")
		if err != nil {
			return err
		}
		wallet, op = &w, o
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return wallet, op, nil
}

func (r *PostgresWalletRepository) Transfer(ctx context.Context, fromID, toID string, amount int64) (*domain.Wallet, *domain.Wallet, error) {
	if !idgen.Valid(fromID) || !idgen.Valid(toID) {
		return nil, nil, domain.ErrWalletNotFound
	}

	var from, to *domain.Wallet
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {

		first, second := fromID, toID
		if second < first {
			first, second = second, first
		}
		locked := make(map[string]*domain.Wallet, 2)
		for _, id := range []string{first, second} {
			w, err := getWallet(ctx, tx, id, true)
			if err != nil {
				return err
			}
			locked[id] = w
		}
		from, to = locked[fromID], locked[toID]

		if from.Balance < amount {
			return domain.ErrInsufficientFunds
		}
		from.Balance -= amount
		to.Balance += amount

		for _, w := range []*domain.Wallet{from, to} {
			if _, err := tx.Exec(ctx,
				`UPDATE wallets SET balance = $2 WHERE id = $1`, w.ID, w.Balance,
			); err != nil {
				return fmt.Errorf("update balance: %w", err)
			}
		}

		if _, err := insertOperation(ctx, tx, from.ID, domain.OperationTransferOut, -amount, from.Balance, to.ID); err != nil {
			return err
		}
		_, err := insertOperation(ctx, tx, to.ID, domain.OperationTransferIn, amount, to.Balance, from.ID)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return from, to, nil
}

func (r *PostgresWalletRepository) History(ctx context.Context, walletID string, page domain.Page) ([]*domain.Operation, error) {
	if !idgen.Valid(walletID) {
		return nil, domain.ErrWalletNotFound
	}
	if _, err := getWallet(ctx, r.pool, walletID, false); err != nil {
		return nil, err
	}

	var limit any
	if page.Limit > 0 {
		limit = page.Limit
	}
	rows, err := r.pool.Query(ctx,
		`SELECT id, wallet_id, type, amount, balance_after, COALESCE(related_wallet::text, ''), created_at
		 FROM operations WHERE wallet_id = $1
		 ORDER BY seq LIMIT $2 OFFSET $3`,
		walletID, limit, page.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("select history: %w", err)
	}
	defer rows.Close()

	result := make([]*domain.Operation, 0)
	for rows.Next() {
		var op domain.Operation
		if err := rows.Scan(&op.ID, &op.WalletID, &op.Type, &op.Amount, &op.BalanceAfter, &op.RelatedWallet, &op.CreatedAt); err != nil {
			return nil, err
		}
		op.CreatedAt = op.CreatedAt.UTC()
		result = append(result, &op)
	}
	return result, rows.Err()
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func getWallet(ctx context.Context, q querier, id string, forUpdate bool) (*domain.Wallet, error) {
	query := `SELECT id, owner, balance, created_at FROM wallets WHERE id = $1`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	var w domain.Wallet
	err := q.QueryRow(ctx, query, id).Scan(&w.ID, &w.Owner, &w.Balance, &w.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrWalletNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("select wallet: %w", err)
	}
	w.CreatedAt = w.CreatedAt.UTC()
	return &w, nil
}

func insertOperation(ctx context.Context, tx pgx.Tx, walletID string, opType domain.OperationType, amount, balanceAfter int64, related string) (*domain.Operation, error) {
	op := domain.Operation{
		ID:            idgen.New(),
		WalletID:      walletID,
		Type:          opType,
		Amount:        amount,
		BalanceAfter:  balanceAfter,
		RelatedWallet: related,
	}
	var relatedArg any
	if related != "" {
		relatedArg = related
	}
	err := tx.QueryRow(ctx,
		`INSERT INTO operations (id, wallet_id, type, amount, balance_after, related_wallet)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING created_at`,
		op.ID, walletID, string(opType), amount, balanceAfter, relatedArg,
	).Scan(&op.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert operation: %w", err)
	}
	op.CreatedAt = op.CreatedAt.UTC()
	return &op, nil
}
