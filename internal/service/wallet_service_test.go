package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"itk-test-task/internal/domain"
)

type memoryStore struct {
	mu       sync.Mutex
	balances map[uuid.UUID]int64
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		balances: make(map[uuid.UUID]int64),
	}
}

func (s *memoryStore) Deposit(_ context.Context, walletID uuid.UUID, amount int64) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.balances[walletID] += amount
	return s.balances[walletID], nil
}

func (s *memoryStore) Withdraw(_ context.Context, walletID uuid.UUID, amount int64) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	balance, ok := s.balances[walletID]
	if !ok {
		return 0, domain.ErrWalletNotFound
	}
	if balance < amount {
		return 0, domain.ErrInsufficientFunds
	}

	s.balances[walletID] = balance - amount
	return s.balances[walletID], nil
}

func (s *memoryStore) GetBalance(_ context.Context, walletID uuid.UUID) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	balance, ok := s.balances[walletID]
	if !ok {
		return 0, domain.ErrWalletNotFound
	}
	return balance, nil
}

func TestWalletService_ApplyOperation_Validation(t *testing.T) {
	t.Parallel()

	svc := NewWalletService(newMemoryStore(), time.Second)
	walletID := uuid.New()

	tests := []struct {
		name string
		op   domain.OperationType
		amt  int64
		want error
	}{
		{
			name: "zero amount",
			op:   domain.OperationDeposit,
			amt:  0,
			want: domain.ErrInvalidAmount,
		},
		{
			name: "negative amount",
			op:   domain.OperationWithdraw,
			amt:  -100,
			want: domain.ErrInvalidAmount,
		},
		{
			name: "unknown operation",
			op:   domain.OperationType("TRANSFER"),
			amt:  100,
			want: domain.ErrInvalidOperations,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := svc.ApplyOperation(context.Background(), walletID, tt.op, tt.amt)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got error %v, want %v", err, tt.want)
			}
		})
	}
}

func TestWalletService_WithdrawInsufficientFunds(t *testing.T) {
	t.Parallel()

	svc := NewWalletService(newMemoryStore(), time.Second)
	walletID := uuid.New()

	if _, err := svc.ApplyOperation(
		context.Background(),
		walletID,
		domain.OperationDeposit,
		100,
	); err != nil {
		t.Fatalf("deposit: %v", err)
	}

	_, err := svc.ApplyOperation(
		context.Background(),
		walletID,
		domain.OperationWithdraw,
		200,
	)
	if !errors.Is(err, domain.ErrInsufficientFunds) {
		t.Fatalf("got error %v, want %v", err, domain.ErrInsufficientFunds)
	}
}

func TestWalletService_ConcurrentDeposits(t *testing.T) {
	t.Parallel()

	store := newMemoryStore()
	svc := NewWalletService(store, 5*time.Second)
	walletID := uuid.New()

	const workers = 1000

	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			if _, err := svc.ApplyOperation(
				context.Background(),
				walletID,
				domain.OperationDeposit,
				1,
			); err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("deposit failed: %v", err)
	}

	balance, err := svc.GetBalance(context.Background(), walletID)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if balance != workers {
		t.Fatalf("got balance %d, want %d", balance, workers)
	}
}
