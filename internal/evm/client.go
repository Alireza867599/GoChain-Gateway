package evm

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

type Client struct {
	ID    *big.Int
	nodes []*ethclient.Client
}

func Dial(ctx context.Context, urls string, id uint64) (*Client, error) {
	c := &Client{ID: new(big.Int).SetUint64(id)}
	for _, url := range strings.Split(urls, ",") {
		node, e := ethclient.DialContext(ctx, strings.TrimSpace(url))
		if e == nil {
			c.nodes = append(c.nodes, node)
		}
	}
	if _, e := c.Head(ctx); e != nil {
		c.Close()
		return nil, errors.New("no healthy RPC for configured chain")
	}
	return c, nil
}

func (c *Client) Close() {
	for _, n := range c.nodes {
		n.Close()
	}
}

// Verify chain identity on each attempt, including fallback providers.
func Do[T any](ctx context.Context, c *Client, fn func(context.Context, *ethclient.Client) (T, error)) (T, error) {
	var zero T
	last := errors.New("RPC unavailable")
	for _, n := range c.nodes {
		sub, cancel := context.WithTimeout(ctx, 3*time.Second)
		id, e := n.ChainID(sub)
		if e == nil && id.Cmp(c.ID) == 0 {
			v, e := fn(sub, n)
			cancel()
			if e == nil || errors.Is(e, ethereum.NotFound) {
				return v, e
			}
			last = e
		} else {
			cancel()
		}
	}
	return zero, last
}

func (c *Client) Head(ctx context.Context) (uint64, error) {
	return Do(ctx, c, func(x context.Context, n *ethclient.Client) (uint64, error) { return n.BlockNumber(x) })
}

func (c *Client) Watch(ctx context.Context, url string, wake chan<- struct{}) {
	for ctx.Err() == nil {
		c.stream(ctx, url, wake)
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (c *Client) stream(ctx context.Context, url string, wake chan<- struct{}) {
	setup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	n, e := ethclient.DialContext(setup, url)
	if e != nil {
		return
	}
	defer n.Close()
	id, e := n.ChainID(setup)
	if e != nil || id.Cmp(c.ID) != 0 {
		return
	}
	heads := make(chan *types.Header, 8)
	sub, e := n.SubscribeNewHead(setup, heads)
	if e != nil {
		return
	}
	defer sub.Unsubscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Err():
			return
		case <-heads:
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	}
}
