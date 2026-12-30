# GoChain Gateway

An EVM transaction relay in Go for local Anvil and Ethereum Sepolia. It prepares transfers, accepts signed transactions, and uses PostgreSQL to keep track of each submission until the chain reports an outcome.

**What happens if a caller times out and retries a payment?** Run the demo to send the same signed transfer from 12 concurrent HTTP requests. It checks for one acceptance, eleven replays and exactly one balance change. It also exercises an ERC-20 transfer and a deliberately reverted transaction.

## Run the demo

Requirements include Go 1.25 or newer, a C compiler for race tests, Make, curl, Docker and Compose v2 with `--wait`. Start from the repository root with ports 5432, 8080 and 8545 free.

```sh
make check
make demo
```

The local stack starts Postgres 17, Anvil with one-second blocks, and the API. No wallet, provider account or .env file is required. The tests generate temporary keys and install a small [Solidity fixture](tests/DemoToken.sol) on Anvil. Look for these results in the test output.

| Check | Expected observation |
| --- | --- |
| Concurrent POSTs | 1 × HTTP 202 and 11 × HTTP 200 |
| Reused key with different bytes | HTTP 409 |
| Native transfer | Recipient gains 12,345 wei |
| Token transfer | 1,000 units split into 725 and 275 |
| Overspend | Receipt reports a revert and balances stay unchanged |
| Lost worker | A new lease recovers the payload and rejects the stale write |
| WebSocket | A new block header arrives |

```sh
curl -fsS http://127.0.0.1:8080/v1/chain
make integration  # repeat against the running stack
make down         # removes the disposable stack and its database
```

Use `make up` to start without running tests. If the local chain resets, recreate the disposable database too. Production funds and mainnet are outside this project's scope.

## Try a signed transfer

With the default local stack running, this helper creates a new Anvil-only account, funds it through the local development RPC and signs a transfer. It prints only the signed bytes.

```sh
raw=$(go run ./cmd/sign-tx -wei 12345)
key="demo-$(date +%s)"
curl -sS http://127.0.0.1:8080/v1/transactions \
  -H 'Content-Type: application/json' -H "Idempotency-Key: $key" \
  -d "{\"raw_transaction\":\"$raw\"}"
```

Repeat the curl command with the same variables, then use `GET /v1/transactions/{hash}` to follow the returned hash. A 202 means the database committed the job. The worker may still be waiting to broadcast it.

## Design

```mermaid
flowchart TD
  A[Wallet or local signer] -->|Signed bytes| B[Go REST API]
  B -->|Insert or replay| C[(PostgreSQL)]
  D[Worker] -->|Claim and save| C
  D -->|Broadcast and verify receipts| E[HTTP RPC providers]
  F[WebSocket heads or timer] --> D
  B -->|Balances and estimates| E
```

- [HTTP API](docs/API.md) covers transfer preparation, integer units, request keys and error responses.
- [Architecture](docs/ARCHITECTURE.md) explains crash recovery, RPC fallback and confirmation boundaries.
- [Security and Sepolia](docs/SECURITY.md) describes the testnet configuration and remaining limits.
- [Testing](docs/TESTING.md) explains the integration suite and how to rebuild the token fixture.

The source is organized around [HTTP handlers](internal/api/server.go), [transaction processing](internal/service/transactions.go), [RPC access](internal/evm), and [persistence](internal/store/postgres.go). The schema is embedded in the binary. GitHub Actions runs the checks and the local demo on pushes and pull requests.

[MIT license](LICENSE)
