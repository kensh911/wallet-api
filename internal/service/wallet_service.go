package service

import (
	"wallet-api/internal/domain"
	"wallet-api/internal/repository"
)

type WalletService struct {
	repo repository.WalletRepository
}

func NewWalletService(repo repository.WalletRepository) *WalletService {
	return &WalletService{repo: repo}
}

func (s *WalletService) CreateWallet(owner string) (*domain.Wallet, error) {
	return s.repo.Create(owner)
}

func (s *WalletService) GetWallet(id string) (*domain.Wallet, error) {
	return s.repo.GetByID(id)
}

func (s *WalletService) ListWallets() ([]*domain.Wallet, error) {
	return s.repo.List()
}

func (s *WalletService) Deposit(walletID string, amount int64) (*domain.Wallet, error) {
	if amount <= 0 {
		return nil, domain.ErrInvalidAmount
	}
	w, _, err := s.repo.ApplyOperation(walletID, amount, domain.OperationDeposit, "")
	return w, err
}

func (s *WalletService) Withdraw(walletID string, amount int64) (*domain.Wallet, error) {
	if amount <= 0 {
		return nil, domain.ErrInvalidAmount
	}
	w, _, err := s.repo.ApplyOperation(walletID, -amount, domain.OperationWithdraw, "")
	return w, err
}

func (s *WalletService) Transfer(fromID, toID string, amount int64) (*domain.Wallet, *domain.Wallet, error) {
	if amount <= 0 {
		return nil, nil, domain.ErrInvalidAmount
	}
	if fromID == toID {
		return nil, nil, domain.ErrSameWallet
	}
	return s.repo.Transfer(fromID, toID, amount)
}

func (s *WalletService) History(walletID string) ([]*domain.Operation, error) {
	return s.repo.History(walletID)
}
