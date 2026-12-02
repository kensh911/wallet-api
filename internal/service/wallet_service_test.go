package service

import (
	"context"
	"errors"
	"testing"

	"wallet-api/internal/domain"
	"wallet-api/internal/repository"
)

var ctx = context.Background()

func newTestService() *WalletService {
	return NewWalletService(repository.NewInMemoryWalletRepository())
}

func TestCreateWallet(t *testing.T) {
	s := newTestService()
	w, err := s.CreateWallet(ctx, "  alice ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.Balance != 0 || w.Owner != "alice" {
		t.Fatalf("unexpected wallet %+v", w)
	}
}

func TestCreateWalletEmptyOwner(t *testing.T) {
	s := newTestService()
	if _, err := s.CreateWallet(ctx, "   "); !errors.Is(err, domain.ErrInvalidOwner) {
		t.Fatalf("expected ErrInvalidOwner, got %v", err)
	}
}

func TestDepositAndWithdraw(t *testing.T) {
	s := newTestService()
	w, _ := s.CreateWallet(ctx, "alice")

	w, err := s.Deposit(ctx, w.ID, 1000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.Balance != 1000 {
		t.Fatalf("expected balance 1000, got %d", w.Balance)
	}

	w, err = s.Withdraw(ctx, w.ID, 400)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.Balance != 600 {
		t.Fatalf("expected balance 600, got %d", w.Balance)
	}
}

func TestWithdrawInsufficientFunds(t *testing.T) {
	s := newTestService()
	w, _ := s.CreateWallet(ctx, "alice")

	if _, err := s.Withdraw(ctx, w.ID, 100); !errors.Is(err, domain.ErrInsufficientFunds) {
		t.Fatalf("expected ErrInsufficientFunds, got %v", err)
	}
}

func TestInvalidAmounts(t *testing.T) {
	s := newTestService()
	a, _ := s.CreateWallet(ctx, "alice")
	b, _ := s.CreateWallet(ctx, "bob")

	for _, amount := range []int64{0, -50} {
		if _, err := s.Deposit(ctx, a.ID, amount); !errors.Is(err, domain.ErrInvalidAmount) {
			t.Errorf("Deposit(%d): expected ErrInvalidAmount, got %v", amount, err)
		}
		if _, err := s.Withdraw(ctx, a.ID, amount); !errors.Is(err, domain.ErrInvalidAmount) {
			t.Errorf("Withdraw(%d): expected ErrInvalidAmount, got %v", amount, err)
		}
		if _, _, err := s.Transfer(ctx, a.ID, b.ID, amount); !errors.Is(err, domain.ErrInvalidAmount) {
			t.Errorf("Transfer(%d): expected ErrInvalidAmount, got %v", amount, err)
		}
	}
}

func TestTransferSuccess(t *testing.T) {
	s := newTestService()
	from, _ := s.CreateWallet(ctx, "alice")
	to, _ := s.CreateWallet(ctx, "bob")

	if _, err := s.Deposit(ctx, from.ID, 1000); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updatedFrom, updatedTo, err := s.Transfer(ctx, from.ID, to.ID, 300)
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
	w, _ := s.CreateWallet(ctx, "alice")

	if _, _, err := s.Transfer(ctx, w.ID, w.ID, 100); !errors.Is(err, domain.ErrSameWallet) {
		t.Fatalf("expected ErrSameWallet, got %v", err)
	}
}

func TestTransferInsufficientFunds(t *testing.T) {
	s := newTestService()
	from, _ := s.CreateWallet(ctx, "alice")
	to, _ := s.CreateWallet(ctx, "bob")

	if _, _, err := s.Transfer(ctx, from.ID, to.ID, 500); !errors.Is(err, domain.ErrInsufficientFunds) {
		t.Fatalf("expected ErrInsufficientFunds, got %v", err)
	}
}

func TestHistory(t *testing.T) {
	s := newTestService()
	w, _ := s.CreateWallet(ctx, "alice")
	_, _ = s.Deposit(ctx, w.ID, 500)
	_, _ = s.Withdraw(ctx, w.ID, 200)

	ops, err := s.History(ctx, w.ID, domain.Page{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ops) != 2 {
		t.Fatalf("expected 2 operations, got %d", len(ops))
	}
	if ops[0].Type != domain.OperationDeposit || ops[1].Type != domain.OperationWithdraw || ops[1].Amount != -200 {
		t.Fatalf("unexpected operations: %+v, %+v", ops[0], ops[1])
	}
}

type pageSpy struct {
	repository.WalletRepository
	got domain.Page
}

func (p *pageSpy) History(_ context.Context, _ string, page domain.Page) ([]*domain.Operation, error) {
	p.got = page
	return nil, nil
}

func TestHistoryPageNormalisation(t *testing.T) {
	cases := []struct {
		in, want domain.Page
	}{
		{domain.Page{}, domain.Page{Limit: DefaultHistoryLimit}},
		{domain.Page{Limit: 10, Offset: 5}, domain.Page{Limit: 10, Offset: 5}},
		{domain.Page{Limit: 10_000, Offset: -3}, domain.Page{Limit: MaxHistoryLimit}},
	}
	for _, c := range cases {
		spy := &pageSpy{}
		_, _ = NewWalletService(spy).History(ctx, "id", c.in)
		if spy.got != c.want {
			t.Errorf("History(%+v) passed %+v, want %+v", c.in, spy.got, c.want)
		}
	}
}
