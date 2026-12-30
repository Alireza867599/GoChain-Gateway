# Testnet operation and trust boundaries

The default Compose project is a disposable local lab. Its ports bind to loopback. Anvil exposes privileged development methods and the local database has a known password. Keep this stack private.

## Sepolia with a host process

Stop the local API first. Use a separate PostgreSQL database and test wallet. Supply the following through your shell or a secret manager. The program reads process environment variables directly.

```sh
export EVM_EXPECTED_CHAIN_ID=11155111
export EVM_CONFIRMATIONS=3
export EVM_POLL_INTERVAL=5s
export HTTP_ADDR=127.0.0.1:8080
export API_TOKEN="$(openssl rand -hex 32)"
unset EVM_WS_URL
# Set EVM_RPC_URL to your Sepolia HTTPS endpoint and DATABASE_URL
# to the dedicated PostgreSQL connection string before continuing.
: "${EVM_RPC_URL:?set your Sepolia endpoint}"
: "${DATABASE_URL:?set a dedicated database URL}"
go run ./cmd/api
```

Optionally supply a matching WSS URL before starting. Confirm the chain ID through the authenticated chain endpoint. Use a separate wallet for signing and only test ETH. The local helper and integration tests target Anvil exclusively. Compose fixes the chain ID to 31337.

## Limits

- A single bearer token protects the API when configured. Sepolia requires 24 or more characters. There is no user isolation, rate limiter, TLS listener or recipient policy.
- Signed bytes authorize a broadcast. Restrict database access and backups. Removing the active payload does not erase historical copies in database logs or backups.
- Signed calls can contain arbitrary calldata. The preparation endpoint does not constrain the submission endpoint. Verify the destination, value, chain, nonce, fees and calldata in a trusted signer.
- The RPC provider is trusted. The confirmation threshold is a local policy. For settlement, independently reconcile canonical chain data and token events.
- Use this project for development and evaluation only. It has not been independently audited.
