# Verification

`make check` checks formatting, runs vet and race-enabled unit tests and builds all packages with a read-only module graph. `make demo` starts the local services and runs the integration suite. Run it from a clean shell without inherited credentials. If you enable local authentication, export the same API_TOKEN for Compose and the tests.

## Running without Docker

Start a dedicated local PostgreSQL 17 database and export its connection string as both DATABASE_URL and TEST_DATABASE_URL. Use a role able to create tables and indexes. The lease test writes an isolated test row and advances its due date to simulate an expired lease.

In separate terminals run the following processes, sharing the database settings.

```sh
anvil --block-time 1 --chain-id 31337 --silent
```

```sh
EVM_WS_URL=ws://127.0.0.1:8545 EVM_POLL_INTERVAL=500ms go run ./cmd/api
```

```sh
make integration
```

The tests use loopback ports 8545 and 8080. They require a disposable chain and invoke anvil_setBalance and anvil_setCode. To exercise HTTP failover set EVM_RPC_URL to `http://127.0.0.1:1,http://127.0.0.1:8545` before starting the API.

## Fixture provenance

DemoToken implements only the functions used by the demo. Anyone can mint. Rebuild the checked-in runtime with Solidity 0.8.28 from the project root.

```sh
solc --metadata-hash none --optimize --bin-runtime tests/DemoToken.sol | tail -1 > tests/DemoToken.hex
git diff -- tests/DemoToken.hex
```

The integration suite validates transfer calldata against the compiled contract by checking both balances. It also forces a failing call, checks the receipt outcome and verifies balances again.
