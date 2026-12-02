package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"wallet-api/internal/idgen"
	"wallet-api/internal/repository"
	"wallet-api/internal/service"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.NewWalletService(repository.NewInMemoryWalletRepository())

	mux := http.NewServeMux()
	NewWalletHandler(svc, log).RegisterRoutes(mux)
	RegisterSystemRoutes(mux, nil)

	srv := httptest.NewServer(Chain(mux, RequestID, Logging(log), Recover(log)))
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, srv *httptest.Server, method, path, body string, out any) int {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s %s: cannot decode %q: %v", method, path, raw, err)
		}
	}
	return resp.StatusCode
}

func createWallet(t *testing.T, srv *httptest.Server, owner string) walletResponse {
	t.Helper()
	var w walletResponse
	if code := do(t, srv, http.MethodPost, "/api/v1/wallets", `{"owner":"`+owner+`"}`, &w); code != http.StatusCreated {
		t.Fatalf("create wallet: status %d", code)
	}
	return w
}

func TestWalletLifecycle(t *testing.T) {
	srv := newTestServer(t)
	alice := createWallet(t, srv, "alice")
	bob := createWallet(t, srv, "bob")

	var w walletResponse
	if code := do(t, srv, http.MethodPost, "/api/v1/wallets/"+alice.ID+"/deposit", `{"amount":1000}`, &w); code != http.StatusOK || w.Balance != 1000 {
		t.Fatalf("deposit: status %d, balance %d", code, w.Balance)
	}
	if code := do(t, srv, http.MethodPost, "/api/v1/wallets/"+alice.ID+"/withdraw", `{"amount":200}`, &w); code != http.StatusOK || w.Balance != 800 {
		t.Fatalf("withdraw: status %d, balance %d", code, w.Balance)
	}

	var tr transferResponse
	body := `{"from_wallet_id":"` + alice.ID + `","to_wallet_id":"` + bob.ID + `","amount":300}`
	if code := do(t, srv, http.MethodPost, "/api/v1/transfers", body, &tr); code != http.StatusOK {
		t.Fatalf("transfer: status %d", code)
	}
	if tr.From.Balance != 500 || tr.To.Balance != 300 {
		t.Fatalf("transfer: unexpected balances %+v", tr)
	}

	var got walletResponse
	if code := do(t, srv, http.MethodGet, "/api/v1/wallets/"+bob.ID, "", &got); code != http.StatusOK || got.Balance != 300 {
		t.Fatalf("get: status %d, balance %d", code, got.Balance)
	}

	var list []walletResponse
	if code := do(t, srv, http.MethodGet, "/api/v1/wallets", "", &list); code != http.StatusOK || len(list) != 2 {
		t.Fatalf("list: status %d, %d wallets", code, len(list))
	}

	var ops []operationResponse
	if code := do(t, srv, http.MethodGet, "/api/v1/wallets/"+alice.ID+"/history", "", &ops); code != http.StatusOK {
		t.Fatalf("history: status %d", code)
	}
	wantTypes := []string{"DEPOSIT", "WITHDRAW", "TRANSFER_OUT"}
	if len(ops) != len(wantTypes) {
		t.Fatalf("history: got %d operations, want %d", len(ops), len(wantTypes))
	}
	for i, typ := range wantTypes {
		if ops[i].Type != typ {
			t.Errorf("history[%d].type = %s, want %s", i, ops[i].Type, typ)
		}
	}
	if ops[2].RelatedWallet != bob.ID || ops[2].Amount != -300 {
		t.Errorf("unexpected transfer entry %+v", ops[2])
	}

	if code := do(t, srv, http.MethodGet, "/api/v1/wallets/"+alice.ID+"/history?limit=1&offset=1", "", &ops); code != http.StatusOK || len(ops) != 1 || ops[0].Type != "WITHDRAW" {
		t.Fatalf("paged history: status %d, ops %+v", code, ops)
	}
}

func TestErrorResponses(t *testing.T) {
	srv := newTestServer(t)
	alice := createWallet(t, srv, "alice")
	bob := createWallet(t, srv, "bob")
	missing := idgen.New()

	cases := []struct {
		name, method, path, body string
		want                     int
	}{
		{"empty owner", http.MethodPost, "/api/v1/wallets", `{"owner":"  "}`, http.StatusBadRequest},
		{"malformed json", http.MethodPost, "/api/v1/wallets", `{"owner":`, http.StatusBadRequest},
		{"unknown field", http.MethodPost, "/api/v1/wallets", `{"owner":"x","admin":true}`, http.StatusBadRequest},
		{"unknown wallet", http.MethodGet, "/api/v1/wallets/" + missing, "", http.StatusNotFound},
		{"deposit to unknown wallet", http.MethodPost, "/api/v1/wallets/" + missing + "/deposit", `{"amount":10}`, http.StatusNotFound},
		{"negative deposit", http.MethodPost, "/api/v1/wallets/" + alice.ID + "/deposit", `{"amount":-1}`, http.StatusUnprocessableEntity},
		{"string amount", http.MethodPost, "/api/v1/wallets/" + alice.ID + "/deposit", `{"amount":"10"}`, http.StatusBadRequest},
		{"overdraft", http.MethodPost, "/api/v1/wallets/" + alice.ID + "/withdraw", `{"amount":1}`, http.StatusUnprocessableEntity},
		{"same wallet transfer", http.MethodPost, "/api/v1/transfers", `{"from_wallet_id":"` + alice.ID + `","to_wallet_id":"` + alice.ID + `","amount":1}`, http.StatusUnprocessableEntity},
		{"transfer without funds", http.MethodPost, "/api/v1/transfers", `{"from_wallet_id":"` + alice.ID + `","to_wallet_id":"` + bob.ID + `","amount":1}`, http.StatusUnprocessableEntity},
		{"bad limit", http.MethodGet, "/api/v1/wallets/" + alice.ID + "/history?limit=abc", "", http.StatusBadRequest},
		{"wrong method", http.MethodDelete, "/api/v1/wallets/" + alice.ID, "", http.StatusMethodNotAllowed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if code := do(t, srv, c.method, c.path, c.body, nil); code != c.want {
				t.Fatalf("status %d, want %d", code, c.want)
			}
		})
	}
}

func TestErrorBodyIsJSON(t *testing.T) {
	srv := newTestServer(t)
	var e errorResponse
	do(t, srv, http.MethodGet, "/api/v1/wallets/"+idgen.New(), "", &e)
	if e.Error != "wallet not found" {
		t.Fatalf("unexpected error body %+v", e)
	}
}

func TestRequestIDIsEchoed(t *testing.T) {
	srv := newTestServer(t)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/healthz", nil)
	req.Header.Set("X-Request-ID", "abc-123")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("X-Request-ID"); got != "abc-123" {
		t.Fatalf("X-Request-ID = %q", got)
	}

	resp, err = srv.Client().Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !idgen.Valid(resp.Header.Get("X-Request-ID")) {
		t.Fatalf("expected generated request id, got %q", resp.Header.Get("X-Request-ID"))
	}
}

func TestSystemRoutes(t *testing.T) {
	srv := newTestServer(t)
	for _, path := range []string{"/healthz", "/readyz", "/swagger/", "/swagger/openapi.yaml"} {
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s: status %d", path, resp.StatusCode)
		}
	}
}

func TestRecoverMiddleware(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := Recover(log)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", bytes.NewReader(nil)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
}
