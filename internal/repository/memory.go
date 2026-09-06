package repository

import (
	"sync"
	"time"

	"wallet-api/internal/domain"

	"wallet-api/internal/idgen"
)

type WalletRepository interface {
	Create(owner string) (*domain.Wallet, error)
	GetByID(id string) (*domain.Wallet, error)
	List() ([]*domain.Wallet, error)
	ApplyOperation(walletID string, delta int64, opType domain.OperationType, relatedWallet string) (*domain.Wallet, *domain.Operation, error)
	Transfer(fromID, toID string, amount int64) (*domain.Wallet, *domain.Wallet, error)
	History(walletID string) ([]*domain.Operation, error)
}

type InMemoryWalletRepository struct {
	mu         sync.Mutex
	wallets    map[string]*domain.Wallet
	operations map[string][]*domain.Operation
}

func NewInMemoryWalletRepository() *InMemoryWalletRepository {
	return &InMemoryWalletRepository{
		wallets:    make(map[string]*domain.Wallet),
		operations: make(map[string][]*domain.Operation),
	}
}

func (r *InMemoryWalletRepository) Create(owner string) (*domain.Wallet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	w := &domain.Wallet{
		ID:        idgen.New(),
		Owner:     owner,
		Balance:   0,
		CreatedAt: time.Now().UTC(),
	}
	r.wallets[w.ID] = w
	return w, nil
}

func (r *InMemoryWalletRepository) GetByID(id string) (*domain.Wallet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	w, ok := r.wallets[id]
	if !ok {
		return nil, domain.ErrWalletNotFound
	}
	copyW := *w
	return &copyW, nil
}

func (r *InMemoryWalletRepository) List() ([]*domain.Wallet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([]*domain.Wallet, 0, len(r.wallets))
	for _, w := range r.wallets {
		copyW := *w
		result = append(result, &copyW)
	}
	return result, nil
}

func (r *InMemoryWalletRepository) ApplyOperation(walletID string, delta int64, opType domain.OperationType, relatedWallet string) (*domain.Wallet, *domain.Operation, error) {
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
		ID:            idgen.New(),
		WalletID:      walletID,
		Type:          opType,
		Amount:        delta,
		BalanceAfter:  newBalance,
		RelatedWallet: relatedWallet,
		CreatedAt:     time.Now().UTC(),
	}
	r.operations[walletID] = append(r.operations[walletID], op)

	copyW := *w
	return &copyW, op, nil
}

func (r *InMemoryWalletRepository) Transfer(fromID, toID string, amount int64) (*domain.Wallet, *domain.Wallet, error) {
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

	outOp := &domain.Operation{
		ID:            idgen.New(),
		WalletID:      from.ID,
		Type:          domain.OperationTransferOut,
		Amount:        -amount,
		BalanceAfter:  from.Balance,
		RelatedWallet: to.ID,
		CreatedAt:     now,
	}
	inOp := &domain.Operation{
		ID:            idgen.New(),
		WalletID:      to.ID,
		Type:          domain.OperationTransferIn,
		Amount:        amount,
		BalanceAfter:  to.Balance,
		RelatedWallet: from.ID,
		CreatedAt:     now,
	}

	r.operations[from.ID] = append(r.operations[from.ID], outOp)
	r.operations[to.ID] = append(r.operations[to.ID], inOp)

	copyFrom := *from
	copyTo := *to
	return &copyFrom, &copyTo, nil
}

func (r *InMemoryWalletRepository) History(walletID string) ([]*domain.Operation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.wallets[walletID]; !ok {
		return nil, domain.ErrWalletNotFound
	}

	ops := r.operations[walletID]
	result := make([]*domain.Operation, len(ops))
	copy(result, ops)
	return result, nil
}
