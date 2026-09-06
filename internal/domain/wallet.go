package domain

import (
	"errors"
	"time"
)

var (
	ErrWalletNotFound     = errors.New("wallet not found")
	ErrInsufficientFunds  = errors.New("insufficient funds")
	ErrInvalidAmount      = errors.New("amount must be positive")
	ErrSameWallet         = errors.New("source and destination wallets must differ")
	ErrWalletAlreadyExist = errors.New("wallet already exists")
)

type OperationType string

const (
	OperationDeposit     OperationType = "DEPOSIT"
	OperationWithdraw    OperationType = "WITHDRAW"
	OperationTransferOut OperationType = "TRANSFER_OUT"
	OperationTransferIn  OperationType = "TRANSFER_IN"
)

type Wallet struct {
	ID        string
	Owner     string
	Balance   int64
	CreatedAt time.Time
}

type Operation struct {
	ID            string
	WalletID      string
	Type          OperationType
	Amount        int64
	BalanceAfter  int64
	RelatedWallet string
	CreatedAt     time.Time
}
