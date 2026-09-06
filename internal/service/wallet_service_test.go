package service

import (
	"testing"

	"wallet-api/internal/domain"
	"wallet-api/internal/repository"
)

func newTestService() *WalletService {
	repo := repository.NewInMemoryWalletRepository()
	return NewWalletService(repo)
}

func TestCreateWallet(t *testing.T) {
	s := newTestService()
	w, err := s.CreateWallet("alice")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.Balance != 0 {
		t.Fatalf("expected zero balance, got %d", w.Balance)
	}
}

func TestDepositAndWithdraw(t *testing.T) {
	s := newTestService()
	w, _ := s.CreateWallet("alice")

	w, err := s.Deposit(w.ID, 1000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.Balance != 1000 {
		t.Fatalf("expected balance 1000, got %d", w.Balance)
	}

	w, err = s.Withdraw(w.ID, 400)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.Balance != 600 {
		t.Fatalf("expected balance 600, got %d", w.Balance)
	}
}

func TestWithdrawInsufficientFunds(t *testing.T) {
	s := newTestService()
	w, _ := s.CreateWallet("alice")

	_, err := s.Withdraw(w.ID, 100)
	if err != domain.ErrInsufficientFunds {
		t.Fatalf("expected ErrInsufficientFunds, got %v", err)
	}
}

func TestDepositInvalidAmount(t *testing.T) {
	s := newTestService()
	w, _ := s.CreateWallet("alice")

	_, err := s.Deposit(w.ID, -50)
	if err != domain.ErrInvalidAmount {
		t.Fatalf("expected ErrInvalidAmount, got %v", err)
	}
}

func TestTransferSuccess(t *testing.T) {
	s := newTestService()
	from, _ := s.CreateWallet("alice")
	to, _ := s.CreateWallet("bob")

	_, err := s.Deposit(from.ID, 1000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updatedFrom, updatedTo, err := s.Transfer(from.ID, to.ID, 300)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updatedFrom.Balance != 700 {
		t.Fatalf("expected sender balance 700, got %d", updatedFrom.Balance)
	}
	if updatedTo.Balance != 300 {
		t.Fatalf("expected receiver balance 300, got %d", updatedTo.Balance)
	}
}

func TestTransferSameWallet(t *testing.T) {
	s := newTestService()
	w, _ := s.CreateWallet("alice")

	_, _, err := s.Transfer(w.ID, w.ID, 100)
	if err != domain.ErrSameWallet {
		t.Fatalf("expected ErrSameWallet, got %v", err)
	}
}

func TestTransferInsufficientFunds(t *testing.T) {
	s := newTestService()
	from, _ := s.CreateWallet("alice")
	to, _ := s.CreateWallet("bob")

	_, _, err := s.Transfer(from.ID, to.ID, 500)
	if err != domain.ErrInsufficientFunds {
		t.Fatalf("expected ErrInsufficientFunds, got %v", err)
	}
}

func TestHistory(t *testing.T) {
	s := newTestService()
	w, _ := s.CreateWallet("alice")
	_, _ = s.Deposit(w.ID, 500)
	_, _ = s.Withdraw(w.ID, 200)

	ops, err := s.History(w.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ops) != 2 {
		t.Fatalf("expected 2 operations, got %d", len(ops))
	}
}
