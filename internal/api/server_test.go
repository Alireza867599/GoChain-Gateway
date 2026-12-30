package api

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	h := Handler(nil, "secret")
	for _, tc := range []struct {
		method, path, body, token string
		code                      int
	}{
		{"GET", "/healthz", "", "", 200},
		{"GET", "/v1/chain", "", "", 401},
		{"GET", "/v1/transactions/0x12", "", "secret", 400},
		{"POST", "/v1/transactions", `{"private_key":"x"}`, "secret", 400},
		{"POST", "/v1/transactions", `{}{}`, "secret", 400},
		{"POST", "/v1/transfers/prepare", `{"amount":"-1"}`, "secret", 400},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer "+tc.token)
		r.Header.Set("Idempotency-Key", "demo")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
	}
}
