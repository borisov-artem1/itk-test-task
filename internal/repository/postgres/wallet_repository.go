package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"itk-test-task/internal/domain"
)

type WalletRepository struct {
	pool *pgxpool.Pool
}

func NewWalletRepository(pool *pgxpool.Pool) *WalletRepository {
	return &WalletRepository{pool: pool}
}

func (r *WalletRepository) Deposit(ctx context.Context, walletId uuid.UUID, amount int64) (int64, error) {
	const query = `
		INSERT INTO wallets (wallet_id, balance)
		VALUES ($1, $2)
		ON CONFLICT (wallet_id) DO UPDATE
		SET balance = wallets.balance + EXCLUDED.balance,
		    updated_at = NOW()
		RETURNING balance
	`

	var balance int64
	if err := r.pool.QueryRow(ctx, query, walletId.String(), amount).Scan(&balance); err != nil {
		return 0, fmt.Errorf("deposit error: %w", err)
	}
	return balance, nil
}

func (r *WalletRepository) Withdraw(ctx context.Context, walletId uuid.UUID, amount int64) (int64, error) {
	const query = `
		UPDATE wallets
		SET balance = balance - $2,
		    updated_at = NOW()
		WHERE wallet_id = $1 AND balance >= $2
		RETURNING balance
	`

	var balance int64
	err := r.pool.QueryRow(ctx, query, walletId.String(), amount).Scan(&balance)
	if err == nil {
		return balance, nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("withdraw error: %w", err)
	}

	var exist bool
	if err := r.pool.QueryRow(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM wallets WHERE wallet_id = $1)`,
		walletId.String(),
	).Scan(&exist); err != nil {
		return 0, fmt.Errorf("withdraw check wallet existence: %w", err)
	}

	if !exist {
		return 0, domain.ErrWalletNotFound
	}

	return 0, domain.ErrInsufficientFunds
}

func (r *WalletRepository) GetBalance(ctx context.Context, walletId uuid.UUID) (int64, error) {
	const query = `SELECT balance FROM wallets WHERE wallet_id = $1`

	var balance int64

	err := r.pool.QueryRow(ctx, query, walletId.String()).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrWalletNotFound
	}

	if err != nil {
		return 0, fmt.Errorf("get balance error: %w", err)
	}

	return balance, nil
}
