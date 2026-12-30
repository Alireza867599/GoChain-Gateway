CREATE TABLE IF NOT EXISTS gateway_jobs (
 chain_id bigint NOT NULL,
 hash text NOT NULL,
 request_key text NOT NULL,
 sender text NOT NULL,
 recipient text NOT NULL,
 nonce numeric(20,0) NOT NULL,
 value_wei numeric(78,0) NOT NULL,
 raw_tx bytea,
 status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','submitted','confirming','confirmed','reverted','unknown')),
 attempts int NOT NULL DEFAULT 0,
 block_number bigint,
 block_hash text,
 gas_used bigint,
 due_at timestamptz NOT NULL DEFAULT now(),
 revision bigint NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(chain_id,hash),
 UNIQUE(chain_id,request_key)
);
CREATE INDEX IF NOT EXISTS gateway_due ON gateway_jobs(chain_id,due_at)
 WHERE status IN ('queued','submitted','confirming');
