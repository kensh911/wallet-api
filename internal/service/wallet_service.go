package service

import (
	"context"
	"strings"

	"wallet-api/internal/domain"
	"wallet-api/internal/repository"
)

const (
	DefaultHistoryLimit = 50
	MaxHistoryLimit     = 500
)

type WalletService struct {
	repo repository.WalletRepository
}

func NewWalletService(repo repository.WalletRepository) *WalletService {
	return &WalletService{repo: repo}
}

func (s *WalletService) CreateWallet(ctx context.Context, owner string) (*domain.Wallet, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return nil, domain.ErrInvalidOwner
	}
	return s.repo.Create(ctx, owner)
}

func (s *WalletService) GetWallet(ctx context.Context, id string) (*domain.Wallet, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *WalletService) ListWallets(ctx context.Context) ([]*domain.Wallet, error) {
	return s.repo.List(ctx)
}

func (s *WalletService) Deposit(ctx context.Context, walletID string, amount int64) (*domain.Wallet, error) {
	if amount <= 0 {
		return nil, domain.ErrInvalidAmount
	}
	w, _, err := s.repo.ApplyOperation(ctx, walletID, amount, domain.OperationDeposit)
	return w, err
}

func (s *WalletService) Withdraw(ctx context.Context, walletID string, amount int64) (*domain.Wallet, error) {
	if amount <= 0 {
		return nil, domain.ErrInvalidAmount
	}
	w, _, err := s.repo.ApplyOperation(ctx, walletID, -amount, domain.OperationWithdraw)
	return w, err
}

func (s *WalletService) Transfer(ctx context.Context, fromID, toID string, amount int64) (*domain.Wallet, *domain.Wallet, error) {
	if amount <= 0 {
		return nil, nil, domain.ErrInvalidAmount
	}
	if fromID == toID {
		return nil, nil, domain.ErrSameWallet
	}
	return s.repo.Transfer(ctx, fromID, toID, amount)
}

func (s *WalletService) History(ctx context.Context, walletID string, page domain.Page) ([]*domain.Operation, error) {
	if page.Limit <= 0 {
		page.Limit = DefaultHistoryLimit
	}
	page.Limit = min(page.Limit, MaxHistoryLimit)
	page.Offset = max(page.Offset, 0)
	return s.repo.History(ctx, walletID, page)
}
