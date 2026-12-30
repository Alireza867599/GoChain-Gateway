package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Alireza867599/gochain-gateway/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrConflict = errors.New("key or hash already bound to another request")

type Job struct {
	Chain     uint64    `json:"chain_id"`
	Hash      string    `json:"hash"`
	Key       string    `json:"-"`
	Sender    string    `json:"from"`
	Recipient string    `json:"to"`
	Nonce     uint64    `json:"nonce,string"`
	Value     string    `json:"value_wei"`
	Status    string    `json:"status"`
	Attempts  int       `json:"broadcast_attempts"`
	Block     *uint64   `json:"block_number,omitempty"`
	BlockHash *string   `json:"block_hash,omitempty"`
	Gas       *uint64   `json:"gas_used,omitempty"`
	Created   time.Time `json:"created_at"`
	Raw       []byte    `json:"-"`
	Revision  int64     `json:"-"`
}

type DB struct {
	*pgxpool.Pool
	Chain uint64
}

func Open(ctx context.Context, url string, max int32, chain uint64) (*DB, error) {
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		return nil, e
	}
	cfg.MaxConns = max
	p, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		return nil, e
	}
	if _, e = p.Exec(ctx, migrations.Schema); e != nil {
		p.Close()
		return nil, e
	}
	return &DB{p, chain}, nil
}

const columns = "chain_id,hash,request_key,sender,recipient,nonce::text,value_wei::text,status,attempts,block_number,block_hash,gas_used,created_at,raw_tx,revision"

func scan(row pgx.Row) (j Job, e error) {
	var nonce string
	e = row.Scan(&j.Chain, &j.Hash, &j.Key, &j.Sender, &j.Recipient, &nonce, &j.Value, &j.Status, &j.Attempts, &j.Block, &j.BlockHash, &j.Gas, &j.Created, &j.Raw, &j.Revision)
	if e == nil {
		j.Nonce, e = strconv.ParseUint(nonce, 10, 64)
	}
	return
}

func (d *DB) Get(ctx context.Context, h string) (Job, error) {
	return scan(d.QueryRow(ctx, "SELECT "+columns+" FROM gateway_jobs WHERE chain_id=$1 AND hash=$2", d.Chain, h))
}

// A single insert commits the payload and its idempotency binding together.
// Read conflicts in a new statement so a concurrent winner is visible.
func (d *DB) Enqueue(ctx context.Context, j Job) (Job, bool, error) {
	inserted, e := scan(d.QueryRow(ctx, `INSERT INTO gateway_jobs(chain_id,hash,request_key,sender,recipient,nonce,value_wei,raw_tx)
 VALUES($1,$2,$3,$4,$5,$6::text::numeric,$7::text::numeric,$8) ON CONFLICT DO NOTHING RETURNING `+columns, d.Chain, j.Hash, j.Key, j.Sender, j.Recipient, strconv.FormatUint(j.Nonce, 10), j.Value, j.Raw))
	if !errors.Is(e, pgx.ErrNoRows) {
		return inserted, false, e
	}
	old, e := d.Get(ctx, j.Hash)
	if errors.Is(e, pgx.ErrNoRows) || (e == nil && old.Key != j.Key) {
		return Job{}, false, ErrConflict
	}
	return old, true, e
}

// A short lease survives worker loss. Revision fencing rejects stale results.
func (d *DB) Claim(ctx context.Context) (Job, error) {
	return scan(d.QueryRow(ctx, `UPDATE gateway_jobs SET due_at=now()+interval '30 seconds',revision=revision+1
 WHERE chain_id=$1 AND hash=(SELECT hash FROM gateway_jobs WHERE chain_id=$1
 AND status IN ('queued','submitted','confirming') AND due_at<=now()
 ORDER BY due_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING `+columns, d.Chain))
}

func (d *DB) Save(ctx context.Context, j Job, delay time.Duration) error {
	tag, e := d.Exec(ctx, `UPDATE gateway_jobs SET status=$4,attempts=$5,block_number=$6,block_hash=$7,gas_used=$8,
 due_at=now()+$9::bigint*interval '1 millisecond',
 raw_tx=CASE WHEN $4 IN ('confirmed','reverted','unknown') THEN NULL ELSE raw_tx END
 WHERE chain_id=$1 AND hash=$2 AND revision=$3`, d.Chain, j.Hash, j.Revision, j.Status, j.Attempts, j.Block, j.BlockHash, j.Gas, delay.Milliseconds())
	if e == nil && tag.RowsAffected() != 1 {
		return errors.New("lease lost")
	}
	return e
}
