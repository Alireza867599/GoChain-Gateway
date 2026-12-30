package service

import (
	"context"
	"errors"
	"log/slog"
	"math/big"
	"time"

	"github.com/Alireza867599/gochain-gateway/internal/evm"
	"github.com/Alireza867599/gochain-gateway/internal/store"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5"
)

type Service struct {
	Chain    *evm.Client
	DB       *store.DB
	Depth    uint64
	Interval time.Duration
}

func Decode(raw, key string, id *big.Int) (store.Job, error) {
	var j store.Job
	b, e := hexutil.Decode(raw)
	var tx types.Transaction
	if e != nil || tx.UnmarshalBinary(b) != nil || !tx.Protected() || tx.ChainId().Cmp(id) != 0 || tx.Type() > types.DynamicFeeTxType || tx.To() == nil || tx.Gas() < 21000 || tx.GasTipCap().Cmp(tx.GasFeeCap()) > 0 {
		return j, evm.ErrInvalid
	}
	from, e := types.Sender(types.LatestSignerForChainID(id), &tx)
	if e != nil {
		return j, evm.ErrInvalid
	}
	return store.Job{Hash: tx.Hash().Hex(), Key: key, Sender: from.Hex(), Recipient: tx.To().Hex(), Nonce: tx.Nonce(), Value: tx.Value().String(), Raw: b}, nil
}

func (s *Service) Run(ctx context.Context, wake <-chan struct{}) {
	tick := time.NewTicker(s.Interval)
	defer tick.Stop()
	for ctx.Err() == nil {
		for i := 0; i < 64; i++ {
			j, e := s.DB.Claim(ctx)
			if errors.Is(e, pgx.ErrNoRows) {
				break
			}
			if e != nil {
				slog.Warn("claim failed")
				break
			}
			sub, cancel := context.WithTimeout(ctx, 15*time.Second)
			delay := s.advance(sub, &j)
			cancel()
			if s.DB.Save(ctx, j, delay) != nil {
				slog.Warn("save failed", "hash", j.Hash)
			} else {
				slog.Info("transaction checked", "hash", j.Hash, "state", j.Status)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-wake:
		}
	}
}

func observe(j *store.Job, r *types.Receipt, head, depth uint64) {
	b := r.BlockNumber.Uint64()
	h := r.BlockHash.Hex()
	j.Block = &b
	j.BlockHash = &h
	j.Gas = &r.GasUsed
	j.Status = "confirming"
	if head >= b && head-b >= depth-1 {
		j.Status = "confirmed"
		if r.Status == 0 {
			j.Status = "reverted"
		}
	}
}

func (s *Service) advance(ctx context.Context, j *store.Job) time.Duration {
	h := common.HexToHash(j.Hash)
	r, e := evm.Do(ctx, s.Chain, func(x context.Context, n *ethclient.Client) (*types.Receipt, error) {
		return n.TransactionReceipt(x, h)
	})
	if e == nil {
		head, e := evm.Do(ctx, s.Chain, func(x context.Context, n *ethclient.Client) (uint64, error) {
			header, e := n.HeaderByNumber(x, r.BlockNumber)
			if e != nil {
				return 0, e
			}
			if header.Hash() != r.BlockHash {
				return 0, errors.New("noncanonical receipt")
			}
			return n.BlockNumber(x)
		})
		if e == nil {
			observe(j, r, head, s.Depth)
		}
		return s.Interval
	}
	if !errors.Is(e, ethereum.NotFound) {
		return s.Interval
	}
	j.Block = nil
	j.BlockHash = nil
	j.Gas = nil
	_, e = evm.Do(ctx, s.Chain, func(x context.Context, n *ethclient.Client) (bool, error) {
		_, pending, e := n.TransactionByHash(x, h)
		return pending, e
	})
	if e == nil {
		j.Status = "submitted"
		return s.Interval
	}
	if !errors.Is(e, ethereum.NotFound) {
		return s.Interval
	}
	if j.Attempts >= 6 {
		j.Status = "unknown"
		return s.Interval
	}
	var tx types.Transaction
	if tx.UnmarshalBinary(j.Raw) != nil {
		j.Status = "unknown"
		return s.Interval
	}
	j.Attempts++
	_, e = evm.Do(ctx, s.Chain, func(x context.Context, n *ethclient.Client) (bool, error) { return true, n.SendTransaction(x, &tx) })
	if e != nil {
		j.Status = "queued"
		return time.Second << j.Attempts
	}
	j.Status = "submitted"
	return s.Interval
}
