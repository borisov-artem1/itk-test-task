package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"itk-test-task/internal/domain"
)

type fakeWalletService struct {
	applyFn func(context.Context, uuid.UUID, domain.OperationType, int64) (int64, error)
	getFn   func(context.Context, uuid.UUID) (int64, error)
}

func (f *fakeWalletService) ApplyOperation(
	ctx context.Context,
	walletID uuid.UUID,
	operationType domain.OperationType,
	amount int64,
) (int64, error) {
	return f.applyFn(ctx, walletID, operationType, amount)
}

func (f *fakeWalletService) GetBalance(ctx context.Context, walletID uuid.UUID) (int64, error) {
	return f.getFn(ctx, walletID)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestHandler_ApplyOperation(t *testing.T) {
	t.Parallel()

	walletID := uuid.New()

	svc := &fakeWalletService{
		applyFn: func(
			_ context.Context,
			gotID uuid.UUID,
			gotOp domain.OperationType,
			gotAmount int64,
		) (int64, error) {
			if gotID != walletID {
				t.Fatalf("got walletID %s, want %s", gotID, walletID)
			}
			if gotOp != domain.OperationDeposit {
				t.Fatalf("got operation %s, want DEPOSIT", gotOp)
			}
			if gotAmount != 1000 {
				t.Fatalf("got amount %d, want 1000", gotAmount)
			}
			return 1000, nil
		},
	}

	h := NewHandler(svc, discardLogger())

	body := `{"walletId":"` + walletID.String() + `","operationType":"DEPOSIT","amount":1000}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusOK)
	}

	var resp walletOperationResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.WalletID != walletID.String() {
		t.Fatalf("got walletId %q, want %q", resp.WalletID, walletID.String())
	}
	if resp.Balance != 1000 {
		t.Fatalf("got balance %d, want 1000", resp.Balance)
	}
}

func TestHandler_ApplyOperation_ErrorMapping(t *testing.T) {
	t.Parallel()

	walletID := uuid.New()

	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{
			name:       "invalid amount",
			err:        domain.ErrInvalidAmount,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid operation",
			err:        domain.ErrInvalidOperations,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "wallet not found",
			err:        domain.ErrWalletNotFound,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "insufficient funds",
			err:        domain.ErrInsufficientFunds,
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name:       "internal error",
			err:        errors.New("boom"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := &fakeWalletService{
				applyFn: func(
					context.Context,
					uuid.UUID,
					domain.OperationType,
					int64,
				) (int64, error) {
					return 0, tt.err
				},
			}

			h := NewHandler(svc, discardLogger())

			body := `{"walletId":"` + walletID.String() + `","operationType":"WITHDRAW","amount":100}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", strings.NewReader(body))
			rec := httptest.NewRecorder()

			h.Routes().ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestHandler_ApplyOperation_InvalidJSON(t *testing.T) {
	t.Parallel()

	h := NewHandler(&fakeWalletService{}, discardLogger())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", strings.NewReader(`{"valletId":`))
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandler_ApplyOperation_InvalidUUID(t *testing.T) {
	t.Parallel()

	h := NewHandler(&fakeWalletService{}, discardLogger())

	body := `{"walletId":"not-a-uuid","operationType":"DEPOSIT","amount":1000}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandler_GetBalance_Success(t *testing.T) {
	t.Parallel()

	walletID := uuid.New()

	svc := &fakeWalletService{
		getFn: func(_ context.Context, gotID uuid.UUID) (int64, error) {
			if gotID != walletID {
				t.Fatalf("got walletID %s, want %s", gotID, walletID)
			}
			return 700, nil
		},
	}

	h := NewHandler(svc, discardLogger())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/wallets/"+walletID.String(), nil)
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusOK)
	}

	var resp walletOperationResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Balance != 700 {
		t.Fatalf("got balance %d, want 700", resp.Balance)
	}
}

func TestHandler_GetBalance_NotFound(t *testing.T) {
	t.Parallel()

	svc := &fakeWalletService{
		getFn: func(context.Context, uuid.UUID) (int64, error) {
			return 0, domain.ErrWalletNotFound
		},
	}

	h := NewHandler(svc, discardLogger())
	walletID := uuid.New()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/wallets/"+walletID.String(), nil)
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusNotFound)
	}
}
