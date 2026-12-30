package evm

import (
	"context"
	"errors"
	"math/big"
	"regexp"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/ethclient"
)

var ErrInvalid = errors.New("invalid transfer")
var decimal = regexp.MustCompile("^(0|[1-9][0-9]{0,77})$")

func Address(s string) bool { return len(s) == 42 && common.IsHexAddress(s) }

type Transfer struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Amount string `json:"amount"`
	Token  string `json:"token,omitempty"`
}

func (t Transfer) Message() (ethereum.CallMsg, error) {
	var m ethereum.CallMsg
	if !Address(t.From) || !Address(t.To) || !decimal.MatchString(t.Amount) {
		return m, ErrInvalid
	}
	v, ok := new(big.Int).SetString(t.Amount, 10)
	to := common.HexToAddress(t.To)
	if !ok || v.BitLen() > 256 || v.Sign() == 0 || to == (common.Address{}) {
		return m, ErrInvalid
	}
	m.From = common.HexToAddress(t.From)
	m.To = &to
	m.Value = v
	if t.Token != "" {
		if !Address(t.Token) {
			return m, ErrInvalid
		}
		token := common.HexToAddress(t.Token)
		m.To = &token
		m.Value = new(big.Int)
		// transfer(address,uint256), two left-padded ABI words
		m.Data = append(common.FromHex("0xa9059cbb"), common.LeftPadBytes(to.Bytes(), 32)...)
		m.Data = append(m.Data, common.LeftPadBytes(v.Bytes(), 32)...)
	}
	return m, nil
}

func (c *Client) Balance(ctx context.Context, owner common.Address, token string) (*big.Int, error) {
	return Do(ctx, c, func(x context.Context, n *ethclient.Client) (*big.Int, error) {
		if token == "" {
			return n.BalanceAt(x, owner, nil)
		}
		addr := common.HexToAddress(token)
		data := append(common.FromHex("0x70a08231"), common.LeftPadBytes(owner.Bytes(), 32)...)
		out, e := n.CallContract(x, ethereum.CallMsg{To: &addr, Data: data}, nil)
		if e != nil || len(out) != 32 {
			return nil, errors.New("balanceOf unavailable")
		}
		return new(big.Int).SetBytes(out), nil
	})
}

func (c *Client) Quote(ctx context.Context, m ethereum.CallMsg) (map[string]any, error) {
	return Do(ctx, c, func(x context.Context, n *ethclient.Client) (map[string]any, error) {
		nonce, e := n.PendingNonceAt(x, m.From)
		if e != nil {
			return nil, e
		}
		price, e := n.SuggestGasPrice(x)
		if e != nil {
			return nil, e
		}
		if len(m.Data) > 0 {
			code, e := n.CodeAt(x, *m.To, nil)
			if e != nil || len(code) == 0 {
				return nil, errors.New("no token contract")
			}
			out, e := n.CallContract(x, m, nil)
			if e != nil || (len(out) != 0 && (len(out) != 32 || new(big.Int).SetBytes(out).Cmp(big.NewInt(1)) != 0)) {
				return nil, errors.New("token simulation failed")
			}
		}
		gas, e := n.EstimateGas(x, m)
		if e != nil {
			return nil, e
		}
		return map[string]any{"chain_id": c.ID.String(), "from": m.From, "to": m.To, "data": hexutil.Encode(m.Data), "value_wei": m.Value.String(), "nonce": new(big.Int).SetUint64(nonce).String(), "gas_limit": gas, "gas_price_wei": price.String()}, nil
	})
}
