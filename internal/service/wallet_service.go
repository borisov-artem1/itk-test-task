package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"itk-test-task/internal/domain"
)

const maxAmount = 1 << 62

type WalletStore interface {
	Deposit(ctx context.Context, walletId uuid.UUID, amount int64) (int64, error)
	Withdraw(ctx context.Context, walletId uuid.UUID, amount int64) (int64, error)
	GetBalance(ctx context.Context, walletId uuid.UUID) (int64, error)
}

type WalletService struct {
	store        WalletStore
	queryTimeout time.Duration
}

func NewWalletService(store WalletStore, queryTimeout time.Duration) *WalletService {
	return &WalletService{
		store:        store,
		queryTimeout: queryTimeout,
	}
}

func (s *WalletService) ApplyOperation(
	ctx context.Context,
	walletId uuid.UUID,
	operationType domain.OperationType,
	amount int64,
) (int64, error) {
	if amount <= 0 || amount > maxAmount {
		return 0, domain.ErrInvalidAmount
	}

	if !operationType.Valid() {
		return 0, domain.ErrInvalidOperations
	}

	queryCtx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()

	switch operationType {
	case domain.OperationDeposit:
		return s.store.Deposit(queryCtx, walletId, amount)
	case domain.OperationWithdraw:
		return s.store.Withdraw(queryCtx, walletId, amount)
	default:
		return 0, domain.ErrInvalidOperations
	}
}

func (s *WalletService) GetBalance(ctx context.Context, walletId uuid.UUID) (int64, error) {
	balanceCtx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()

	return s.store.GetBalance(balanceCtx, walletId)
}
