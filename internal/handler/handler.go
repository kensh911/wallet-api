package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"wallet-api/internal/domain"
	"wallet-api/internal/service"
)

type WalletHandler struct {
	service *service.WalletService
}

func NewWalletHandler(s *service.WalletService) *WalletHandler {
	return &WalletHandler{service: s}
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Owner) == "" {
		writeError(w, http.StatusBadRequest, "owner is required")
		return
	}

	wallet, err := h.service.CreateWallet(req.Owner)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, toWalletResponse(wallet))
}

func (h *WalletHandler) listWallets(w http.ResponseWriter, r *http.Request) {
	wallets, err := h.service.ListWallets()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	result := make([]walletResponse, 0, len(wallets))
	for _, wl := range wallets {
		result = append(result, toWalletResponse(wl))
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *WalletHandler) getWallet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	wallet, err := h.service.GetWallet(id)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toWalletResponse(wallet))
}

func (h *WalletHandler) deposit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req amountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	wallet, err := h.service.Deposit(id, req.Amount)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toWalletResponse(wallet))
}

func (h *WalletHandler) withdraw(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req amountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	wallet, err := h.service.Withdraw(id, req.Amount)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toWalletResponse(wallet))
}

func (h *WalletHandler) transfer(w http.ResponseWriter, r *http.Request) {
	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	from, to, err := h.service.Transfer(req.FromWalletID, req.ToWalletID, req.Amount)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]walletResponse{
		"from": toWalletResponse(from),
		"to":   toWalletResponse(to),
	})
}

func (h *WalletHandler) history(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ops, err := h.service.History(id)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	result := make([]operationResponse, 0, len(ops))
	for _, op := range ops {
		result = append(result, toOperationResponse(op))
	}
	writeJSON(w, http.StatusOK, result)
}

func handleServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrWalletNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrSameWallet):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
