# GoChain Gateway

GoChain Gateway is a Go service that prepares ETH and ERC-20 transfers, relays signed transactions to an EVM network, and tracks their receipts in PostgreSQL. Your wallet signs the transaction. The gateway never needs your private key.

**What happens when a withdrawal request times out?** A client can retry with the same signed bytes and request key. The gateway returns the original transaction record, even if the first HTTP response never reached the client.

The local demo sends **12 concurrent requests** for one transfer and checks that the recipient receives exactly **12,345 wei**.

## Quick start

From the repository root, use Go 1.25+, a C compiler for race tests, Make, curl, Docker, and Docker Compose v2 with support for `--wait`. The local stack uses ports `5432`, `8080`, and `8545`.

```sh
make check
make demo
```

`make check` runs formatting checks, `go vet`, race-enabled unit tests, and a build. `make demo` starts the API, PostgreSQL 17, and a local Anvil chain, then runs the integration suite. No wallet, RPC provider account, or environment file is required.

| Scenario | What the tests verify |
| --- | --- |
| Concurrent retries | One request returns `202` and eleven return `200` |
| Conflicting requests | Reusing a key for different signed bytes returns `409` |
| ERC-20 transfer | The sender keeps 725 of 1,000 base units and the recipient receives 275 |
| Reverted transfer | An attempted overspend leaves both token balances unchanged |
| Worker interruption | A new worker recovers the job after its lease expires and stale updates fail |
| Block notifications | Anvil delivers a new block header over WebSocket |

## Try a transfer

The demo leaves the stack running. To start it without running the tests, use `make up`.

The following example uses Bash and [jq](https://jqlang.org/). The [local signing helper](cmd/sign-tx/main.go) creates a temporary account, funds it on Anvil, and signs a transfer. Run the whole example in one shell.

```bash
base=http://127.0.0.1:8080/v1
curl -fsS "$base/chain" | jq

raw=$(go run ./cmd/sign-tx -wei 12345)
key="demo-$(date +%s)-$RANDOM"
body=$(jq -nc --arg raw "$raw" '{raw_transaction: $raw}')

submit() {
  curl -fsS "$base/transactions" \
    -H 'Content-Type: application/json' \
    -H "Idempotency-Key: $key" \
    -d "$body"
}

first=$(submit)
hash=$(jq -er '.transaction.hash' <<< "$first")
jq '{idempotent_replay, transaction}' <<< "$first"

# Retry the same request and compare the hash.
submit | jq '{idempotent_replay, hash: .transaction.hash}'

# Repeat this lookup after a few blocks to see the receipt details.
curl -fsS "$base/transactions/$hash" | jq '.transaction'
```

The first response reports `idempotent_replay: false`. The retry returns `true` with the same hash. A `202 Accepted` response means PostgreSQL saved the job. Check the transaction status to see whether it succeeded on-chain.

When finished, run `make down` to remove the local containers **and their database volumes**.

## How it works

```mermaid
flowchart TD
    Wallet[Wallet or signer] -->|Signed transaction| API[Go REST API]
    API -->|Save or replay| DB[(PostgreSQL)]
    Worker[Transaction worker] <-->|Claim jobs and save receipts| DB
    Worker -->|Broadcast and check receipts| RPC[EVM JSON-RPC]
    API -->|Read balances and estimate gas| RPC
    Heads[WebSocket heads or timer] --> Worker
```

1. **Validate.** The API checks the signed envelope and chain ID, recovers the sender, and computes the transaction hash.
2. **Persist.** PostgreSQL stores the signed payload and request key together. Each chain has unique constraints on both the key and hash.
3. **Broadcast.** A worker claims a job with a time-limited lease. After an interruption, it checks whether the network already knows the hash before resending the same bytes.
4. **Confirm.** The worker checks the receipt against the canonical block header and waits for the configured confirmation depth. Polling continues if WebSocket notifications stop.

A transaction can progress from `queued` to `submitted` and `confirming`, then finish as `confirmed` or `reverted`. If the worker exhausts its broadcast attempts without locating the transaction, it records `unknown`. Reconcile the original hash and sender nonce before signing a replacement.

## HTTP API

| Method | Route | Purpose |
| --- | --- | --- |
| GET | `/healthz` | Check process liveness |
| GET | `/v1/chain` | Check database and RPC connectivity, chain ID, and block height |
| GET | `/v1/balances/{address}` | Read the native balance in wei |
| GET | `/v1/balances/{address}?token={contract}` | Read an ERC-20 balance in base units |
| POST | `/v1/transfers/prepare` | Estimate gas and prepare unsigned transfer parameters |
| POST | `/v1/transactions` | Queue a signed transaction with an `Idempotency-Key` |
| GET | `/v1/transactions/{hash}` | Read status, block details, and gas used |

Use decimal strings for amounts in the smallest unit. The preparation endpoint reads the pending nonce without reserving it. Clients signing multiple transactions from one account must coordinate nonce allocation.

## Networks and safeguards

- **Anvil · 31337** — The default Compose stack binds to loopback and uses disposable development credentials. Keep it private.
- **Sepolia · 11155111** — Run the API on the host with a dedicated database, a Sepolia RPC endpoint, and a bearer token. Follow the [Sepolia setup guide](docs/SECURITY.md). The integration suite targets Anvil only.

This project is intended for development and testnet evaluation. The gateway can relay arbitrary signed contract calls. It does not enforce withdrawal limits or recipient policies, and it stops checking for reorganizations after the configured confirmation depth. It has not been audited for real-fund custody or settlement.

## Documentation

[API examples](docs/API.md) · [Architecture and recovery](docs/ARCHITECTURE.md) · [Testing without Docker](docs/TESTING.md) · [Security and Sepolia](docs/SECURITY.md) · [MIT license](LICENSE)
