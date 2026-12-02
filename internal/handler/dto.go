package handler

import (
	"time"

	"wallet-api/internal/domain"
)

type createWalletRequest struct {
	Owner string `json:"owner"`
}

type amountRequest struct {
	Amount int64 `json:"amount"`
}

type transferRequest struct {
	FromWalletID string `json:"from_wallet_id"`
	ToWalletID   string `json:"to_wallet_id"`
	Amount       int64  `json:"amount"`
}

type walletResponse struct {
	ID        string `json:"id"`
	Owner     string `json:"owner"`
	Balance   int64  `json:"balance"`
	CreatedAt string `json:"created_at"`
}

type operationResponse struct {
	ID            string `json:"id"`
	WalletID      string `json:"wallet_id"`
	Type          string `json:"type"`
	Amount        int64  `json:"amount"`
	BalanceAfter  int64  `json:"balance_after"`
	RelatedWallet string `json:"related_wallet,omitempty"`
	CreatedAt     string `json:"created_at"`
}

type transferResponse struct {
	From walletResponse `json:"from"`
	To   walletResponse `json:"to"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func toWalletResponse(w *domain.Wallet) walletResponse {
	return walletResponse{
		ID:        w.ID,
		Owner:     w.Owner,
		Balance:   w.Balance,
		CreatedAt: w.CreatedAt.Format(time.RFC3339Nano),
	}
}

func toOperationResponse(o *domain.Operation) operationResponse {
	return operationResponse{
		ID:            o.ID,
		WalletID:      o.WalletID,
		Type:          string(o.Type),
		Amount:        o.Amount,
		BalanceAfter:  o.BalanceAfter,
		RelatedWallet: o.RelatedWallet,
		CreatedAt:     o.CreatedAt.Format(time.RFC3339Nano),
	}
}
