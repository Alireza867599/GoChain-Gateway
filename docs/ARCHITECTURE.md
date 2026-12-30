# Transaction processing

The gateway has one configured chain per process. The HTTP handler decodes the transaction, checks its chain ID and signature, recovers the sender, and derives the hash locally. PostgreSQL commits the job and its unique request key in one insert. If a concurrent insert wins, the losing request reads the committed row in a fresh statement and compares the key.

## Worker ownership

A single SQL update selects a due row with `FOR UPDATE SKIP LOCKED`, advances its deadline by 30 seconds and increments its revision. No database lock is held during network calls. Results are saved only if the revision still matches. Workers process up to 64 jobs per sweep, one at a time per process. Both a timer and optional WebSocket new-head notifications trigger sweeps. Notifications are coalesced and respect job deadlines.

If a worker exits after sending but before saving, the next worker checks for a receipt and then a known transaction by hash. If neither exists it can rebroadcast the same signed bytes. This provides at-least-once delivery attempts. The RPC and PostgreSQL cannot commit atomically. A caller that signs a new transaction with a new nonce and key can still cause a second payment.

## Status transitions

| Status | Meaning |
| --- | --- |
| queued | Persisted and awaiting broadcast or retry |
| submitted | Sent to a node or seen by hash |
| confirming | Receipt observed in a canonical block below target depth |
| confirmed | Receipt succeeded at target depth |
| reverted | Receipt failed at target depth |
| unknown | Broadcast attempt budget exhausted with no observed transaction, or unreadable payload |

The inclusion block counts as confirmation one. A receipt at block 100 reaches depth two at block 101. The worker compares the receipt block hash with the header at that height before updating. A missing receipt clears tentative metadata and triggers reconciliation. Terminal jobs discard their stored raw bytes and stop polling. A deep reorganization after completion needs separate reconciliation. A successful EVM receipt alone cannot establish the economic outcome of arbitrary token code.

Failed sends back off from two seconds through 64 seconds. After six recorded broadcast rounds, a missing transaction becomes unknown. Check the original hash and sender nonce before considering any replacement. A transaction that stays visible in the mempool can remain submitted indefinitely.

## Provider behavior

Set `EVM_RPC_URL` to an ordered comma-separated list. Each attempt checks chain ID and has a three-second timeout inside the operation deadline. An RPC error can trigger fallback. A normal missing result ends that lookup. There is no provider quorum, so stale reads remain possible. A WebSocket outage leaves polling active.

## Upgrading from the scaffold

The embedded schema creates `gateway_jobs` and its due-time index at startup. Older `transactions` and `idempotency_keys` tables are left untouched. Their rows are not imported. Use a fresh demo database. Reconcile any previously submitted hashes separately before changing systems.
