# HTTP API

Use `http://127.0.0.1:8080` locally. With `API_TOKEN` configured, include `Authorization: Bearer <token>` on every route except health. Send JSON objects with no extra fields. Body limit is 256 KiB.

| Method and route | Result |
| --- | --- |
| GET /healthz | Liveness only |
| GET /v1/chain | Chain ID and block height after RPC and DB checks |
| GET /v1/balances/{address} | Native balance in wei |
| GET /v1/balances/{address}?token={contract} | Token balance in base units |
| POST /v1/transfers/prepare | Unsigned legacy transaction parameters |
| POST /v1/transactions | Durable signed submission |
| GET /v1/transactions/{hash} | Stored status and available receipt fields |

## Prepare

```sh
curl -sS http://127.0.0.1:8080/v1/transfers/prepare \
  -H 'Content-Type: application/json' \
  -d '{"from":"0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266","to":"0x000000000000000000000000000000000000beef","amount":"12345"}'
```

For ERC-20, add a `token` contract address. Amounts are positive uint256 decimal strings in wei or token base units. Fractions, exponents, signs and leading zeros are rejected. The token contract becomes the transaction destination and the intended beneficiary is encoded inside the calldata.

The response contains `chain_id`, `from`, `to`, `nonce`, `value_wei`, `gas_price_wei`, `gas_limit` and hex `data`. The gas limit is a number. Other quantities are strings. The signer must verify all fields and coordinate pending nonces. The estimate reserves nothing. Token simulation accepts empty return data or an ABI true value from a contract.

## Submit and poll

See the [shell example](../README.md#try-a-signed-transfer). Supply `Idempotency-Key` using 1–128 letters, digits or `._:-` (ASCII). The JSON field `raw_transaction` contains a 0x-prefixed signed envelope. Supported types are protected legacy, access-list and dynamic-fee transactions with a destination. Contract deployment is excluded.

First acceptance returns 202. An exact replay returns 200. Both include `idempotent_replay` and a `transaction` object. A different key for the same hash or a different hash for the same key returns 409. Keys are scoped by chain across the whole instance.

Poll with the returned `transaction.hash`. The record includes sender, destination, native value, nonce, status, broadcast attempts and creation time. Once mined it includes block number, block hash and gas used. For tokens the native value is usually zero. Check token balances or logs separately.

Errors use a short code such as `{"error":"invalid_transaction"}`. Invalid input returns 400, invalid authentication 401, unknown stored hash 404, unavailable quote or balance 502 and storage or readiness failure 503. On ambiguous submission failures retry with identical bytes and key.
