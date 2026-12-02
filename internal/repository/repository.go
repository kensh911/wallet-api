package repository

import (
	"context"

	"wallet-api/internal/domain"
)

type WalletRepository interface {
	Create(ctx context.Context, owner string) (*domain.Wallet, error)
	GetByID(ctx context.Context, id string) (*domain.Wallet, error)
	List(ctx context.Context) ([]*domain.Wallet, error)
	ApplyOperation(ctx context.Context, walletID string, delta int64, opType domain.OperationType) (*domain.Wallet, *domain.Operation, error)
	Transfer(ctx context.Context, fromID, toID string, amount int64) (*domain.Wallet, *domain.Wallet, error)
	History(ctx context.Context, walletID string, page domain.Page) ([]*domain.Operation, error)
}
