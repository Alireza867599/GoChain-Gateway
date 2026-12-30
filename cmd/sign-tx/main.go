// Command sign-tx funds a fresh ephemeral account on loopback Anvil only.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/big"
	"time"

	"github.com/Alireza867599/gochain-gateway/internal/evm"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

func main() {
	to := flag.String("to", "0x000000000000000000000000000000000000beef", "recipient")
	amount := flag.String("wei", "1000", "positive integer wei")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	n, e := ethclient.DialContext(ctx, "http://127.0.0.1:8545")
	check(e)
	defer n.Close()
	id, e := n.ChainID(ctx)
	check(e)
	if id.Cmp(big.NewInt(31337)) != 0 {
		log.Fatal("requires Anvil chain 31337")
	}
	key, e := crypto.GenerateKey()
	check(e)
	from := crypto.PubkeyToAddress(key.PublicKey)
	m, e := (evm.Transfer{From: from.Hex(), To: *to, Amount: *amount}).Message()
	check(e)
	check(n.Client().CallContext(ctx, nil, "anvil_setBalance", from, "0xde0b6b3a7640000"))
	price, e := n.SuggestGasPrice(ctx)
	check(e)
	tx := types.NewTransaction(0, *m.To, m.Value, 100000, price, nil)
	signed, e := types.SignTx(tx, types.LatestSignerForChainID(id), key)
	check(e)
	b, e := signed.MarshalBinary()
	check(e)
	fmt.Println(hexutil.Encode(b))
}

func check(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
