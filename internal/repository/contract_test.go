package repository

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"wallet-api/internal/domain"
	"wallet-api/internal/idgen"
)

func runContractTests(t *testing.T, newRepo func(t *testing.T) WalletRepository) {
	ctx := context.Background()

	t.Run("create and get", func(t *testing.T) {
		r := newRepo(t)
		created, err := r.Create(ctx, "alice")
		mustNoErr(t, err)
		if created.Balance != 0 || created.Owner != "alice" || !idgen.Valid(created.ID) {
			t.Fatalf("unexpected wallet %+v", created)
		}

		got, err := r.GetByID(ctx, created.ID)
		mustNoErr(t, err)
		if got.ID != created.ID || got.Owner != "alice" {
			t.Fatalf("got %+v, want %+v", got, created)
		}
	})

	t.Run("get unknown wallet", func(t *testing.T) {
		r := newRepo(t)
		for _, id := range []string{idgen.New(), "not-a-uuid"} {
			if _, err := r.GetByID(ctx, id); !errors.Is(err, domain.ErrWalletNotFound) {
				t.Fatalf("GetByID(%q): expected ErrWalletNotFound, got %v", id, err)
			}
		}
	})

	t.Run("list", func(t *testing.T) {
		r := newRepo(t)
		for _, owner := range []string{"alice", "bob", "carol"} {
			_, err := r.Create(ctx, owner)
			mustNoErr(t, err)
		}
		list, err := r.List(ctx)
		mustNoErr(t, err)
		if len(list) != 3 {
			t.Fatalf("expected 3 wallets, got %d", len(list))
		}
	})

	t.Run("apply operations", func(t *testing.T) {
		r := newRepo(t)
		w, _ := r.Create(ctx, "alice")

		w, op, err := r.ApplyOperation(ctx, w.ID, 1000, domain.OperationDeposit)
		mustNoErr(t, err)
		if w.Balance != 1000 || op.BalanceAfter != 1000 || op.Amount != 1000 {
			t.Fatalf("unexpected state after deposit: wallet %+v, op %+v", w, op)
		}

		w, _, err = r.ApplyOperation(ctx, w.ID, -400, domain.OperationWithdraw)
		mustNoErr(t, err)
		if w.Balance != 600 {
			t.Fatalf("expected 600, got %d", w.Balance)
		}
	})

	t.Run("overdraft is rejected and not recorded", func(t *testing.T) {
		r := newRepo(t)
		w, _ := r.Create(ctx, "alice")
		_, _, _ = r.ApplyOperation(ctx, w.ID, 100, domain.OperationDeposit)

		_, _, err := r.ApplyOperation(ctx, w.ID, -101, domain.OperationWithdraw)
		if !errors.Is(err, domain.ErrInsufficientFunds) {
			t.Fatalf("expected ErrInsufficientFunds, got %v", err)
		}
		assertBalance(t, r, w.ID, 100)
		assertHistoryLen(t, r, w.ID, 1)
	})

	t.Run("apply to unknown wallet", func(t *testing.T) {
		r := newRepo(t)
		_, _, err := r.ApplyOperation(ctx, idgen.New(), 100, domain.OperationDeposit)
		if !errors.Is(err, domain.ErrWalletNotFound) {
			t.Fatalf("expected ErrWalletNotFound, got %v", err)
		}
	})

	t.Run("transfer", func(t *testing.T) {
		r := newRepo(t)
		a, _ := r.Create(ctx, "alice")
		b, _ := r.Create(ctx, "bob")
		_, _, _ = r.ApplyOperation(ctx, a.ID, 1000, domain.OperationDeposit)

		from, to, err := r.Transfer(ctx, a.ID, b.ID, 300)
		mustNoErr(t, err)
		if from.Balance != 700 || to.Balance != 300 {
			t.Fatalf("unexpected balances: from %d, to %d", from.Balance, to.Balance)
		}

		ops, err := r.History(ctx, b.ID, domain.Page{})
		mustNoErr(t, err)
		if len(ops) != 1 || ops[0].Type != domain.OperationTransferIn || ops[0].RelatedWallet != a.ID || ops[0].Amount != 300 {
			t.Fatalf("unexpected receiver history: %+v", ops)
		}
		ops, err = r.History(ctx, a.ID, domain.Page{})
		mustNoErr(t, err)
		last := ops[len(ops)-1]
		if last.Type != domain.OperationTransferOut || last.Amount != -300 || last.BalanceAfter != 700 {
			t.Fatalf("unexpected sender operation: %+v", last)
		}
	})

	t.Run("failed transfer changes nothing", func(t *testing.T) {
		r := newRepo(t)
		a, _ := r.Create(ctx, "alice")
		b, _ := r.Create(ctx, "bob")
		_, _, _ = r.ApplyOperation(ctx, a.ID, 100, domain.OperationDeposit)

		if _, _, err := r.Transfer(ctx, a.ID, b.ID, 500); !errors.Is(err, domain.ErrInsufficientFunds) {
			t.Fatalf("expected ErrInsufficientFunds, got %v", err)
		}
		if _, _, err := r.Transfer(ctx, a.ID, idgen.New(), 50); !errors.Is(err, domain.ErrWalletNotFound) {
			t.Fatalf("expected ErrWalletNotFound, got %v", err)
		}
		assertBalance(t, r, a.ID, 100)
		assertBalance(t, r, b.ID, 0)
		assertHistoryLen(t, r, a.ID, 1)
		assertHistoryLen(t, r, b.ID, 0)
	})

	t.Run("history order and pagination", func(t *testing.T) {
		r := newRepo(t)
		w, _ := r.Create(ctx, "alice")
		for i := int64(1); i <= 5; i++ {
			_, _, err := r.ApplyOperation(ctx, w.ID, i, domain.OperationDeposit)
			mustNoErr(t, err)
		}

		ops, err := r.History(ctx, w.ID, domain.Page{Limit: 2, Offset: 1})
		mustNoErr(t, err)
		if len(ops) != 2 || ops[0].Amount != 2 || ops[1].Amount != 3 {
			t.Fatalf("unexpected page: %+v", ops)
		}

		ops, err = r.History(ctx, w.ID, domain.Page{Offset: 10})
		mustNoErr(t, err)
		if len(ops) != 0 {
			t.Fatalf("expected empty page, got %d items", len(ops))
		}

		if _, err := r.History(ctx, idgen.New(), domain.Page{}); !errors.Is(err, domain.ErrWalletNotFound) {
			t.Fatalf("expected ErrWalletNotFound, got %v", err)
		}
	})

	t.Run("concurrent withdrawals never overdraw", func(t *testing.T) {
		r := newRepo(t)
		w, _ := r.Create(ctx, "alice")
		_, _, _ = r.ApplyOperation(ctx, w.ID, 1000, domain.OperationDeposit)

		const workers = 50
		var ok, insufficient atomic.Int64
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				_, _, err := r.ApplyOperation(ctx, w.ID, -100, domain.OperationWithdraw)
				switch {
				case err == nil:
					ok.Add(1)
				case errors.Is(err, domain.ErrInsufficientFunds):
					insufficient.Add(1)
				default:
					t.Errorf("unexpected error: %v", err)
				}
			})
		}
		wg.Wait()

		if ok.Load() != 10 || insufficient.Load() != workers-10 {
			t.Fatalf("expected 10 successful withdrawals, got %d (rejected %d)", ok.Load(), insufficient.Load())
		}
		assertBalance(t, r, w.ID, 0)
		assertHistoryLen(t, r, w.ID, 11)
	})

	t.Run("concurrent opposite transfers keep total and do not deadlock", func(t *testing.T) {
		r := newRepo(t)
		a, _ := r.Create(ctx, "alice")
		b, _ := r.Create(ctx, "bob")
		_, _, _ = r.ApplyOperation(ctx, a.ID, 5000, domain.OperationDeposit)
		_, _, _ = r.ApplyOperation(ctx, b.ID, 5000, domain.OperationDeposit)

		const workers = 100
		var wg sync.WaitGroup
		for i := range workers {
			from, to := a.ID, b.ID
			if i%2 == 1 {
				from, to = to, from
			}
			wg.Go(func() {
				if _, _, err := r.Transfer(ctx, from, to, 10); err != nil {
					t.Errorf("transfer failed: %v", err)
				}
			})
		}
		wg.Wait()

		wa, err := r.GetByID(ctx, a.ID)
		mustNoErr(t, err)
		wb, err := r.GetByID(ctx, b.ID)
		mustNoErr(t, err)
		if wa.Balance+wb.Balance != 10000 {
			t.Fatalf("money was created or lost: %d + %d", wa.Balance, wb.Balance)
		}
		if wa.Balance != 5000 || wb.Balance != 5000 {
			t.Fatalf("expected balanced result, got %d / %d", wa.Balance, wb.Balance)
		}
		assertHistoryLen(t, r, a.ID, 1+workers)
	})
}

func mustNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func assertBalance(t *testing.T, r WalletRepository, id string, want int64) {
	t.Helper()
	w, err := r.GetByID(context.Background(), id)
	mustNoErr(t, err)
	if w.Balance != want {
		t.Fatalf("balance = %d, want %d", w.Balance, want)
	}
}

func assertHistoryLen(t *testing.T, r WalletRepository, id string, want int) {
	t.Helper()
	ops, err := r.History(context.Background(), id, domain.Page{})
	mustNoErr(t, err)
	if len(ops) != want {
		t.Fatalf("history length = %d, want %d", len(ops), want)
	}
}
