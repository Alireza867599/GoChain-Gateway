//go:build integration

package tests

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Alireza867599/gochain-gateway/internal/store"
	"github.com/jackc/pgx/v5"
)

func TestLeaseRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://gochain:gochain_dev_password@127.0.0.1:5432/gochain?sslmode=disable"
	}
	// Isolate this job from the API worker and other test runs.
	chain := uint64(time.Now().UnixNano())
	open := func() *store.DB {
		d, e := store.Open(ctx, url, 2, chain)
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	first := open()
	defer first.Close()
	row := store.Job{Hash: "lease", Key: "test", Value: "1", Raw: []byte{1, 2, 3}}
	if _, _, e := first.Enqueue(ctx, row); e != nil {
		t.Fatal(e)
	}
	old, e := first.Claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	first.Close()
	second := open()
	defer second.Close()
	defer second.Exec(ctx, "DELETE FROM gateway_jobs WHERE chain_id=$1", chain)
	if _, e = second.Claim(ctx); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("active lease was claimable", e)
	}
	// Advance the lease deadline instead of sleeping for 30 seconds.
	if _, e = second.Exec(ctx, "UPDATE gateway_jobs SET due_at=now() WHERE chain_id=$1", chain); e != nil {
		t.Fatal(e)
	}
	current, e := second.Claim(ctx)
	if e != nil || current.Revision <= old.Revision || string(current.Raw) != string(row.Raw) {
		t.Fatal("recovery failed", e)
	}
	if second.Save(ctx, old, 0) == nil {
		t.Fatal("stale worker could write")
	}
	current.Status = "confirmed"
	if e = second.Save(ctx, current, 0); e != nil {
		t.Fatal(e)
	}
	saved, e := second.Get(ctx, row.Hash)
	if e != nil || saved.Raw != nil || saved.Status != "confirmed" {
		t.Fatal("terminal payload retention", e)
	}
}
