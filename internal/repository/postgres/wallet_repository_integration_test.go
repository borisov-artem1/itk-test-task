//go:build integration

package postgres

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"itk-test-task/internal/domain"
)

func TestWalletRepositoryConcurrentDeposits(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	poolCfg.MaxConns = 50

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	defer pool.Close()

	const createTable = `
		CREATE TABLE IF NOT EXISTS wallets (
			wallet_id UUID PRIMARY KEY,
			balance BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			CONSTRAINT wallets_balance_non_negative CHECK (balance >= 0)
		)
	`
	if _, err := pool.Exec(ctx, createTable); err != nil {
		t.Fatalf("create table: %v", err)
	}

	walletID := uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(
			context.Background(),
			`DELETE FROM wallets WHERE wallet_id = $1`,
			walletID.String(),
		)
	})

	repo := NewWalletRepository(pool)

	const workers = 1000

	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			if _, err := repo.Deposit(ctx, walletID, 1); err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("deposit failed: %v", err)
	}

	balance, err := repo.GetBalance(ctx, walletID)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if balance != workers {
		t.Fatalf("got balance %d, want %d", balance, workers)
	}
}

func TestWalletRepositoryConcurrentWithdraws(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	poolCfg.MaxConns = 50

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	defer pool.Close()

	const createTable = `
		CREATE TABLE IF NOT EXISTS wallets (
			wallet_id UUID PRIMARY KEY,
			balance BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			CONSTRAINT wallets_balance_non_negative CHECK (balance >= 0)
		)
	`
	if _, err := pool.Exec(ctx, createTable); err != nil {
		t.Fatalf("create table: %v", err)
	}

	walletID := uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(
			context.Background(),
			`DELETE FROM wallets WHERE wallet_id = $1`,
			walletID.String(),
		)
	})

	repo := NewWalletRepository(pool)

	const (
		initialBalance = 500
		workers        = 1000
		withdrawAmount = 1
	)

	if _, err := repo.Deposit(ctx, walletID, initialBalance); err != nil {
		t.Fatalf("deposit: %v", err)
	}

	var (
		wg            sync.WaitGroup
		mu            sync.Mutex
		successCount  int
		insuffCount   int
		unexpectedErr []error
	)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			_, err := repo.Withdraw(ctx, walletID, withdrawAmount)

			mu.Lock()
			defer mu.Unlock()

			switch {
			case err == nil:
				successCount++
			case errors.Is(err, domain.ErrInsufficientFunds):
				insuffCount++
			default:
				unexpectedErr = append(unexpectedErr, err)
			}
		}()
	}

	wg.Wait()

	for _, err := range unexpectedErr {
		t.Errorf("unexpected withdraw error: %v", err)
	}

	if successCount != initialBalance {
		t.Errorf("got %d successful withdraws, want %d", successCount, initialBalance)
	}
	if insuffCount != workers-initialBalance {
		t.Errorf("got %d insufficient-funds errors, want %d", insuffCount, workers-initialBalance)
	}

	balance, err := repo.GetBalance(ctx, walletID)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if balance != 0 {
		t.Fatalf("got balance %d, want 0", balance)
	}
}
