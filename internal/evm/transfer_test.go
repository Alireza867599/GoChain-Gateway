package evm

import (
	"github.com/ethereum/go-ethereum/common/hexutil"
	"math/big"
	"strings"
	"testing"
)

func TestExactAmounts(t *testing.T) {
	tr := Transfer{From: "0x" + strings.Repeat("a", 40), To: "0x" + strings.Repeat("b", 40), Amount: "9007199254740993"}
	m, e := tr.Message()
	if e != nil || m.Value.String() != tr.Amount {
		t.Fatal(e)
	}
	tr.Token = tr.From
	m, e = tr.Message()
	if e != nil || m.Value.Sign() != 0 || hexutil.Encode(m.Data) != "0xa9059cbb"+strings.Repeat("0", 24)+tr.To[2:]+strings.Repeat("0", 50)+"20000000000001" {
		t.Fatal(hexutil.Encode(m.Data), e)
	}
	for _, a := range []string{"0", "-1", "1.1", "01", "1e18", new(big.Int).Lsh(big.NewInt(1), 256).String()} {
		tr.Amount = a
		if _, e := tr.Message(); e == nil {
			t.Error(a)
		}
	}
}
