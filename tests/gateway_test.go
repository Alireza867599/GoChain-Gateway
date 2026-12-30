//go:build integration

package tests

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Alireza867599/gochain-gateway/internal/evm"
	"github.com/Alireza867599/gochain-gateway/internal/store"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

//go:embed DemoToken.hex
var runtimeHex string

const rpc = "http://127.0.0.1:8545"
const base = "http://127.0.0.1:8080/v1"

var client = &http.Client{Timeout: 15 * time.Second}

func request(path, key string, body any) (int, []byte, error) {
	method := "GET"
	var data []byte
	if body != nil {
		method = "POST"
		data, _ = json.Marshal(body)
	}
	req, e := http.NewRequest(method, base+path, bytes.NewReader(data))
	if e != nil {
		return 0, nil, e
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Authorization", "Bearer "+os.Getenv("API_TOKEN"))
	resp, e := client.Do(req)
	if e != nil {
		return 0, nil, e
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(resp.Body)
	return resp.StatusCode, b, e
}

func call(t *testing.T, path, key string, body any, want int, out any) {
	t.Helper()
	code, b, e := request(path, key, body)
	if e != nil || code != want {
		t.Fatalf("%s returned %d %s %v", path, code, b, e)
	}
	if out != nil {
		if e = json.Unmarshal(b, out); e != nil {
			t.Fatal(e)
		}
	}
}

func TestGateway(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	n, e := ethclient.DialContext(ctx, rpc)
	check(e)
	defer n.Close()
	id, e := n.ChainID(ctx)
	check(e)
	var info struct {
		ID string `json:"chain_id"`
	}
	call(t, "/chain", "", nil, 200, &info)
	if id.String() != "31337" || info.ID != "31337" {
		t.Fatal("requires local Anvil")
	}
	key, e := crypto.GenerateKey()
	check(e)
	from := crypto.PubkeyToAddress(key.PublicKey)
	token := crypto.CreateAddress(from, 100)
	to := crypto.CreateAddress(from, 101)
	check(n.Client().CallContext(ctx, nil, "anvil_setBalance", from, "0xde0b6b3a7640000"))
	check(n.Client().CallContext(ctx, nil, "anvil_setCode", token, "0x"+strings.TrimSpace(runtimeHex)))
	// Make a signed request locally. Every replay uses exactly the same bytes.
	sign := func(nonce uint64, recipient common.Address, value int64, data []byte) (string, map[string]string) {
		tx := types.NewTransaction(nonce, recipient, big.NewInt(value), 120000, big.NewInt(5000000000), data)
		signed, e := types.SignTx(tx, types.LatestSignerForChainID(id), key)
		check(e)
		raw, e := signed.MarshalBinary()
		check(e)
		return signed.Hash().Hex(), map[string]string{"raw_transaction": hexutil.Encode(raw)}
	}
	await := func(h, status string) {
		for i := 0; i < 100; i++ {
			var out struct {
				Job store.Job `json:"transaction"`
			}
			call(t, "/transactions/"+h, "", nil, 200, &out)
			if out.Job.Status == status {
				if out.Job.Block == nil || out.Job.Gas == nil || out.Job.Hash != h {
					t.Fatal("missing receipt metadata")
				}
				t.Logf("%s %s block=%d gas=%d", h, status, *out.Job.Block, *out.Job.Gas)
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatal("timeout", h, status)
	}
	h, body := sign(0, to, 12345, nil)
	results := make(chan int, 12)
	for i := 0; i < cap(results); i++ {
		go func() {
			code, b, e := request("/transactions", h, body)
			if e != nil || !bytes.Contains(b, []byte(h)) || bytes.Contains(b, []byte(body["raw_transaction"])) {
				code = 0
			}
			results <- code
		}()
	}
	counts := map[int]int{}
	for i := 0; i < cap(results); i++ {
		counts[<-results]++
	}
	if counts[202] != 1 || counts[200] != 11 {
		t.Fatal(counts)
	}
	t.Log("concurrent submissions", counts)
	call(t, "/transactions", "other-"+h, body, 409, nil)
	await(h, "confirmed")
	bal, e := n.BalanceAt(ctx, to, nil)
	check(e)
	if bal.Int64() != 12345 {
		t.Fatal(bal)
	}
	mint := append(crypto.Keccak256([]byte("mint(uint256)"))[:4], common.LeftPadBytes(big.NewInt(1000).Bytes(), 32)...)
	mh, mb := sign(1, token, 0, mint)
	call(t, "/transactions", h, mb, 409, nil)
	call(t, "/transactions", mh, mb, 202, nil)
	await(mh, "confirmed")
	tr := evm.Transfer{From: from.Hex(), To: to.Hex(), Token: token.Hex(), Amount: "275"}
	var quote struct {
		Data  string
		Nonce string
		To    common.Address
	}
	call(t, "/transfers/prepare", "", tr, 200, &quote)
	if quote.Nonce != "2" || quote.To != token {
		t.Fatal("bad quote")
	}
	payload, e := hexutil.Decode(quote.Data)
	check(e)
	th, tb := sign(2, token, 0, payload)
	call(t, "/transactions", th, tb, 202, nil)
	await(th, "confirmed")
	balance := func(a common.Address, want string) {
		var got struct{ Amount string }
		call(t, "/balances/"+a.Hex()+"?token="+token.Hex(), "", nil, 200, &got)
		if got.Amount != want {
			t.Fatal(a, got.Amount, want)
		}
	}
	balance(to, "275")
	balance(from, "725")
	// Force an underflow in the fixture, bypassing preflight.
	copy(payload[len(payload)-32:], common.LeftPadBytes(big.NewInt(999).Bytes(), 32))
	rh, rb := sign(3, token, 0, payload)
	call(t, "/transactions", rh, rb, 202, nil)
	await(rh, "reverted")
	balance(to, "275")
	balance(from, "725")
	t.Log("token balance unchanged after revert")
}

func TestHeadStream(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, e := evm.Dial(ctx, "http://127.0.0.1:1,"+rpc, 31337)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	wake := make(chan struct{}, 1)
	go c.Watch(ctx, "ws://127.0.0.1:8545", wake)
	select {
	case <-wake:
		t.Log("received newHeads")
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
