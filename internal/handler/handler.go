package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"wallet-api/internal/domain"
	"wallet-api/internal/service"
)

const maxBodyBytes = 1 << 20

type WalletHandler struct {
	service *service.WalletService
	log     *slog.Logger
}

func NewWalletHandler(s *service.WalletService, log *slog.Logger) *WalletHandler {
	return &WalletHandler{service: s, log: log}
}

func (h *WalletHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/wallets", h.createWallet)
	mux.HandleFunc("GET /api/v1/wallets", h.listWallets)
	mux.HandleFunc("GET /api/v1/wallets/{id}", h.getWallet)
	mux.HandleFunc("POST /api/v1/wallets/{id}/deposit", h.deposit)
	mux.HandleFunc("POST /api/v1/wallets/{id}/withdraw", h.withdraw)
	mux.HandleFunc("GET /api/v1/wallets/{id}/history", h.history)
	mux.HandleFunc("POST /api/v1/transfers", h.transfer)
}

func (h *WalletHandler) createWallet(w http.ResponseWriter, r *http.Request) {
	var req createWalletRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	wallet, err := h.service.CreateWallet(r.Context(), req.Owner)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toWalletResponse(wallet))
}

func (h *WalletHandler) listWallets(w http.ResponseWriter, r *http.Request) {
	wallets, err := h.service.ListWallets(r.Context())
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	result := make([]walletResponse, 0, len(wallets))
	for _, wl := range wallets {
		result = append(result, toWalletResponse(wl))
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *WalletHandler) getWallet(w http.ResponseWriter, r *http.Request) {
	wallet, err := h.service.GetWallet(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toWalletResponse(wallet))
}

func (h *WalletHandler) deposit(w http.ResponseWriter, r *http.Request) {
	var req amountRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	wallet, err := h.service.Deposit(r.Context(), r.PathValue("id"), req.Amount)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toWalletResponse(wallet))
}

func (h *WalletHandler) withdraw(w http.ResponseWriter, r *http.Request) {
	var req amountRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	wallet, err := h.service.Withdraw(r.Context(), r.PathValue("id"), req.Amount)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toWalletResponse(wallet))
}

func (h *WalletHandler) transfer(w http.ResponseWriter, r *http.Request) {
	var req transferRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	from, to, err := h.service.Transfer(r.Context(), req.FromWalletID, req.ToWalletID, req.Amount)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transferResponse{
		From: toWalletResponse(from),
		To:   toWalletResponse(to),
	})
}

func (h *WalletHandler) history(w http.ResponseWriter, r *http.Request) {
	page, ok := parsePage(w, r)
	if !ok {
		return
	}

	ops, err := h.service.History(r.Context(), r.PathValue("id"), page)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	result := make([]operationResponse, 0, len(ops))
	for _, op := range ops {
		result = append(result, toOperationResponse(op))
	}
	writeJSON(w, http.StatusOK, result)
}

func parsePage(w http.ResponseWriter, r *http.Request) (domain.Page, bool) {
	var page domain.Page
	for name, dst := range map[string]*int{"limit": &page.Limit, "offset": &page.Offset} {
		raw := r.URL.Query().Get(name)
		if raw == "" {
			continue
		}
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			writeError(w, http.StatusBadRequest, name+" must be a non-negative integer")
			return page, false
		}
		*dst = v
	}
	return page, true
}

func (h *WalletHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrWalletNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrInvalidOwner):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrSameWallet):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:

		h.log.ErrorContext(r.Context(), "request failed",
			"method", r.Method, "path", r.URL.Path, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
