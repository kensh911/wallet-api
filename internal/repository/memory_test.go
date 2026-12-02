package repository

import "testing"

func TestInMemoryRepository(t *testing.T) {
	runContractTests(t, func(*testing.T) WalletRepository {
		return NewInMemoryWalletRepository()
	})
}
