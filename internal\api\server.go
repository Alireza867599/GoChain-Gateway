
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Alireza867599/gochain-gateway/internal/evm"
	"github.com/Alireza867599/gochain-gateway/internal/service"
	"github.com/Alireza867599/gochain-gateway/internal/store"
	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5"
)

var keyPattern = regexp.MustCompile("^[A-Za-z0-9._:-]{1,128}$")
var hashPattern = regexp.MustCompile("^0x[0-9a-fA-F]{64}$")

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]string{"error": code})
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "invalid_json")
		return false
	}
	return true
}

func Handler(s *service.Service, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /v1/chain", func(w http.ResponseWriter, r *http.Request) {
		head, e := s.Chain.Head(r.Context())
		if e != nil || s.DB.Ping(r.Context()) != nil {
			fail(w, 503, "unavailable")
			return
		}
		respond(w, 200, map[string]any{"chain_id": s.Chain.ID.String(), "block_number": head})
	})
	mux.HandleFunc("GET /v1/balances/{address}", func(w http.ResponseWriter, r *http.Request) {
		a, t := r.PathValue("address"), r.URL.Query().Get("token")
		if !evm.Address(a) || (t != "" && !evm.Address(t)) {
			fail(w, 400, "invalid_address")
			return
		}
		b, e := s.Chain.Balance(r.Context(), common.HexToAddress(a), t)
		if e != nil {
			fail(w, 502, "balance_unavailable")
			return
		}
		out := map[string]string{"address": a, "amount": b.String(), "token": t}
		if t == "" {
			out["balance_wei"] = b.String()
		}
		respond(w, 200, out)
	})
	mux.HandleFunc("POST /v1/transfers/prepare", func(w http.ResponseWriter, r *http.Request) {
		var t evm.Transfer
		if !read(w, r, &t) {
			return
		}
		m, e := t.Message()
		if e != nil {
			fail(w, 400, "invalid_transfer")
			return
		}
		q, e := s.Chain.Quote(r.Context(), m)
		if e != nil {
			fail(w, 502, "quote_unavailable")
			return
		}
		respond(w, 200, q)
	})
	mux.HandleFunc("POST /v1/transactions", func(w http.ResponseWriter, r *http.Request) {
		k := r.Header.Get("Idempotency-Key")
		if !keyPattern.MatchString(k) {
			fail(w, 400, "invalid_key")
			return
		}
		var input struct {
			Raw string `json:"raw_transaction"`
		}
		if !read(w, r, &input) {
			return
		}
		j, e := service.Decode(input.Raw, k, s.Chain.ID)
		if e != nil {
			fail(w, 400, "invalid_transaction")
			return
		}
		saved, replay, e := s.DB.Enqueue(r.Context(), j)
		if errors.Is(e, store.ErrConflict) {
			fail(w, 409, "idempotency_conflict")
			return
		}
		if e != nil {
			fail(w, 503, "storage_unavailable")
			return
		}
		code := 202
		if replay {
			code = 200
		}
		respond(w, code, map[string]any{"transaction": saved, "idempotent_replay": replay})
	})
	mux.HandleFunc("GET /v1/transactions/{hash}", func(w http.ResponseWriter, r *http.Request) {
		h := r.PathValue("hash")
		if !hashPattern.MatchString(h) {
			fail(w, 400, "invalid_hash")
			return
		}
		j, e := s.DB.Get(r.Context(), strings.ToLower(h))
		if errors.Is(e, pgx.ErrNoRows) {
			fail(w, 404, "not_found")
			return
		}
		if e != nil {
			fail(w, 503, "storage_unavailable")
			return
		}
		respond(w, 200, map[string]any{"transaction": j})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token != "" && r.URL.Path != "/healthz" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			fail(w, 401, "unauthorized")
			return
		}
		start := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		req := r.WithContext(ctx)
		mux.ServeHTTP(w, req)
		slog.Info("http", "route", req.Pattern, "ms", time.Since(start).Milliseconds())
	})
}
