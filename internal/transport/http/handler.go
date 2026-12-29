package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"io"
	"itk-test-task/internal/domain"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type WalletService interface {
	ApplyOperation(ctx context.Context,
		walletId uuid.UUID,
		operationType domain.OperationType,
		amount int64,
	) (int64, error)
	GetBalance(ctx context.Context, walletId uuid.UUID) (int64, error)
}

type Handler struct {
	service WalletService
	log     *slog.Logger
}

func NewHandler(service WalletService, log *slog.Logger) *Handler {
	return &Handler{
		service: service,
		log:     log,
	}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(h.loggingMiddleware)

	r.Post("/api/v1/wallet", h.applyOperation)
	r.Get("/api/v1/wallets/{walletID}", h.getBalance)
	r.Get("/health", h.health)

	return r
}

func (h *Handler) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}

		h.log.Info(
			"http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

type walletOperationRequest struct {
	WalletID      string `json:"walletId"`
	OperationType string `json:"operationType"`
	Amount        int64  `json:"amount"`
}

func (r walletOperationRequest) walletID() (uuid.UUID, error) {
	if r.WalletID == "" {
		return uuid.Nil, errors.New("walletId is required")
	}

	id, err := uuid.Parse(r.WalletID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid walletId: %w", err)
	}
	return id, nil
}

type walletOperationResponse struct {
	WalletID string `json:"walletId"`
	Balance  int64  `json:"balance"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (h *Handler) applyOperation(w http.ResponseWriter, r *http.Request) {
	var req walletOperationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	walletID, err := req.walletID()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	op := domain.OperationType(strings.ToUpper(strings.TrimSpace(req.OperationType)))

	balance, err := h.service.ApplyOperation(r.Context(), walletID, op, req.Amount)
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, walletOperationResponse{
		WalletID: walletID.String(),
		Balance:  balance,
	})
}

func (h *Handler) getBalance(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "walletID")

	walletID, err := uuid.Parse(rawID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid wallet UUID")
		return
	}

	balance, err := h.service.GetBalance(r.Context(), walletID)
	if err != nil {
		h.handleDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, walletOperationResponse{
		WalletID: walletID.String(),
		Balance:  balance,
	})
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) handleDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrInvalidOperations):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrWalletNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		h.log.Error("internal error", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON object")
	}

	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	payload, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
