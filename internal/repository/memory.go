package repository

import (
	"context"
	"sort"
	"sync"
	"time"

	"wallet-api/internal/domain"
	"wallet-api/internal/idgen"
)

type InMemoryWalletRepository struct {
	mu         sync.RWMutex
	wallets    map[string]*domain.Wallet
	operations map[string][]*domain.Operation
}

var _ WalletRepository = (*InMemoryWalletRepository)(nil)

func NewInMemoryWalletRepository() *InMemoryWalletRepository {
	return &InMemoryWalletRepository{
		wallets:    make(map[string]*domain.Wallet),
		operations: make(map[string][]*domain.Operation),
	}
}

func (r *InMemoryWalletRepository) Create(_ context.Context, owner string) (*domain.Wallet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	w := &domain.Wallet{
		ID:        idgen.New(),
		Owner:     owner,
		CreatedAt: time.Now().UTC(),
	}
	r.wallets[w.ID] = w
	copyW := *w
	return &copyW, nil
}

func (r *InMemoryWalletRepository) GetByID(_ context.Context, id string) (*domain.Wallet, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	w, ok := r.wallets[id]
	if !ok {
		return nil, domain.ErrWalletNotFound
	}
	copyW := *w
	return &copyW, nil
}

func (r *InMemoryWalletRepository) List(_ context.Context) ([]*domain.Wallet, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*domain.Wallet, 0, len(r.wallets))
	for _, w := range r.wallets {
		copyW := *w
		result = append(result, &copyW)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}

func (r *InMemoryWalletRepository) ApplyOperation(_ context.Context, walletID string, delta int64, opType domain.OperationType) (*domain.Wallet, *domain.Operation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	w, ok := r.wallets[walletID]
	if !ok {
		return nil, nil, domain.ErrWalletNotFound
	}

	newBalance := w.Balance + delta
	if newBalance < 0 {
		return nil, nil, domain.ErrInsufficientFunds
	}
	w.Balance = newBalance

	op := &domain.Operation{
		ID:           idgen.New(),
		WalletID:     walletID,
		Type:         opType,
		Amount:       delta,
		BalanceAfter: newBalance,
		CreatedAt:    time.Now().UTC(),
	}
	r.operations[walletID] = append(r.operations[walletID], op)

	copyW, copyOp := *w, *op
	return &copyW, &copyOp, nil
}

func (r *InMemoryWalletRepository) Transfer(_ context.Context, fromID, toID string, amount int64) (*domain.Wallet, *domain.Wallet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	from, ok := r.wallets[fromID]
	if !ok {
		return nil, nil, domain.ErrWalletNotFound
	}
	to, ok := r.wallets[toID]
	if !ok {
		return nil, nil, domain.ErrWalletNotFound
	}
	if from.Balance < amount {
		return nil, nil, domain.ErrInsufficientFunds
	}

	from.Balance -= amount
	to.Balance += amount
	now := time.Now().UTC()

	r.operations[from.ID] = append(r.operations[from.ID], &domain.Operation{
		ID:            idgen.New(),
		WalletID:      from.ID,
		Type:          domain.OperationTransferOut,
		Amount:        -amount,
		BalanceAfter:  from.Balance,
		RelatedWallet: to.ID,
		CreatedAt:     now,
	})
	r.operations[to.ID] = append(r.operations[to.ID], &domain.Operation{
		ID:            idgen.New(),
		WalletID:      to.ID,
		Type:          domain.OperationTransferIn,
		Amount:        amount,
		BalanceAfter:  to.Balance,
		RelatedWallet: from.ID,
		CreatedAt:     now,
	})

	copyFrom, copyTo := *from, *to
	return &copyFrom, &copyTo, nil
}

func (r *InMemoryWalletRepository) History(_ context.Context, walletID string, page domain.Page) ([]*domain.Operation, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if _, ok := r.wallets[walletID]; !ok {
		return nil, domain.ErrWalletNotFound
	}

	ops := r.operations[walletID]
	start := min(page.Offset, len(ops))
	end := len(ops)
	if page.Limit > 0 {
		end = min(start+page.Limit, len(ops))
	}

	result := make([]*domain.Operation, 0, end-start)
	for _, op := range ops[start:end] {
		copyOp := *op
		result = append(result, &copyOp)
	}
	return result, nil
}
