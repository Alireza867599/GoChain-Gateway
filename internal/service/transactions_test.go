package service

import (
	"github.com/Alireza867599/gochain-gateway/internal/store"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"math/big"
	"testing"
)

func TestSignedEnvelope(t *testing.T) {
	id := big.NewInt(31337)
	key, e := crypto.GenerateKey()
	if e != nil {
		t.Fatal(e)
	}
	to := common.HexToAddress("0xbeef")
	tx := types.NewTx(&types.DynamicFeeTx{ChainID: id, To: &to, Gas: 21000, GasFeeCap: big.NewInt(99), GasTipCap: big.NewInt(1), Value: big.NewInt(123)})
	raw, _ := tx.MarshalBinary()
	if _, e := Decode(hexutil.Encode(raw), "key", id); e == nil {
		t.Fatal("unsigned transaction")
	}
	signed, e := types.SignTx(tx, types.LatestSignerForChainID(id), key)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ = signed.MarshalBinary()
	j, e := Decode(hexutil.Encode(raw), "key", id)
	if e != nil || j.Sender != crypto.PubkeyToAddress(key.PublicKey).Hex() || j.Value != "123" {
		t.Fatal(j.Hash, e)
	}
	if _, e := Decode(hexutil.Encode(raw), "key", big.NewInt(11155111)); e == nil {
		t.Fatal("wrong network")
	}
}

func TestConfirmationBoundaryAndReplacement(t *testing.T) {
	var j store.Job
	r := &types.Receipt{BlockNumber: big.NewInt(10), Status: 1}
	observe(&j, r, 10, 2)
	if j.Status != "confirming" {
		t.Fatal(j.Status)
	}
	r.BlockNumber = big.NewInt(11)
	r.BlockHash = common.HexToHash("0x1234")
	observe(&j, r, 11, 2)
	if j.Status != "confirming" || *j.Block != 11 || *j.BlockHash != r.BlockHash.Hex() {
		t.Fatal(j.Status)
	}
	observe(&j, r, 12, 2)
	if j.Status != "confirmed" {
		t.Fatal(j.Status)
	}
	r.Status = 0
	observe(&j, r, 11, 1)
	if j.Status != "reverted" {
		t.Fatal(j.Status)
	}
}
