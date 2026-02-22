package chain

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/core/types"
)

// ERC20ABI is a minimal ABI for common read calls.
const ERC20ABI = `[
	{"constant":true,"inputs":[{"name":"account","type":"address"}],"name":"balanceOf","outputs":[{"name":"","type":"uint256"}],"payable":false,"stateMutability":"view","type":"function"},
	{"constant":true,"inputs":[{"name":"owner","type":"address"},{"name":"spender","type":"address"}],"name":"allowance","outputs":[{"name":"","type":"uint256"}],"payable":false,"stateMutability":"view","type":"function"},
	{"constant":true,"inputs":[],"name":"decimals","outputs":[{"name":"","type":"uint8"}],"payable":false,"stateMutability":"view","type":"function"},
	{"constant":true,"inputs":[],"name":"symbol","outputs":[{"name":"","type":"string"}],"payable":false,"stateMutability":"view","type":"function"}
]`

type Caller interface {
	CallContract(ctx context.Context, msg ethereum.CallMsg, blockNumber *big.Int) ([]byte, error)
}

type Client struct {
	c Caller

	// ec is optional but required for log filtering.
	ec *ethclient.Client

	erc20 abi.ABI
}

func balanceTimeout() time.Duration {
	// Default: 15s (public RPCs can be slow). Override via CHAIN_BALANCE_TIMEOUT.
	// Examples: "5s", "20s".
	if v := strings.TrimSpace(os.Getenv("CHAIN_BALANCE_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return 15 * time.Second
}

func balanceRetries() int {
	// Default: 2 retries (total attempts = 1 + retries). Override via CHAIN_BALANCE_RETRIES.
	if v := strings.TrimSpace(os.Getenv("CHAIN_BALANCE_RETRIES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return 2
}

func Dial(rpcURL string) (*Client, error) {
	if strings.TrimSpace(rpcURL) == "" {
		return nil, errors.New("empty rpc url")
	}
	ec, err := ethclient.Dial(rpcURL)
	if err != nil {
		return nil, err
	}
	// Ensure we're on the expected chain. Default to Sepolia (11155111).
	// Override via CHAIN_ID if needed (e.g., local anvil).
	wantChainID := big.NewInt(11155111)
	if v := strings.TrimSpace(os.Getenv("CHAIN_ID")); v != "" {
		if n, ok := new(big.Int).SetString(v, 10); ok {
			wantChainID = n
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	chainID, cidErr := ec.ChainID(ctx)
	cancel()
	if cidErr != nil {
		return nil, fmt.Errorf("get chain id: %w", cidErr)
	}
	if wantChainID != nil && chainID.Cmp(wantChainID) != 0 {
		return nil, fmt.Errorf("unexpected chain id: got=%s want=%s", chainID.String(), wantChainID.String())
	}
	parsed, err := abi.JSON(strings.NewReader(ERC20ABI))
	if err != nil {
		return nil, err
	}
	return &Client{c: ec, ec: ec, erc20: parsed}, nil
}

func NewFromCaller(c Caller) (*Client, error) {
	parsed, err := abi.JSON(strings.NewReader(ERC20ABI))
	if err != nil {
		return nil, err
	}
	return &Client{c: c, erc20: parsed}, nil
}

// FilterLogs queries logs by address and topics.
// Requires the client to be created by Dial (so we have a real ethclient).
func (c *Client) FilterLogs(ctx context.Context, q ethereum.FilterQuery) ([]types.Log, error) {
	if c == nil || c.ec == nil {
		return nil, errors.New("ethclient not configured")
	}
	return c.ec.FilterLogs(ctx, q)
}

func (c *Client) BalanceOf(ctx context.Context, token common.Address, owner common.Address) (*big.Int, error) {
	data, err := c.erc20.Pack("balanceOf", owner)
	if err != nil {
		return nil, err
	}

	// Light retries to tolerate flaky public RPCs.
	// Attempts = 1 + retries.
	attempts := 1 + balanceRetries()
	var out []byte
	var lastErr error
	for i := 0; i < attempts; i++ {
		ct, cancel := context.WithTimeout(ctx, balanceTimeout())
		out, lastErr = c.c.CallContract(ct, ethereum.CallMsg{To: &token, Data: data}, nil)
		cancel()
		if lastErr == nil {
			break
		}
		// small backoff
		time.Sleep(time.Duration(i+1) * 200 * time.Millisecond)
	}
	if lastErr != nil {
		return nil, lastErr
	}
	vals, err := c.erc20.Unpack("balanceOf", out)
	if err != nil {
		return nil, err
	}
	if len(vals) != 1 {
		return nil, fmt.Errorf("unexpected balanceOf outputs: %d", len(vals))
	}
	b, ok := vals[0].(*big.Int)
	if !ok {
		return nil, fmt.Errorf("unexpected balanceOf type %T", vals[0])
	}
	return b, nil
}

func (c *Client) Allowance(ctx context.Context, token common.Address, owner common.Address, spender common.Address) (*big.Int, error) {
	data, err := c.erc20.Pack("allowance", owner, spender)
	if err != nil {
		return nil, err
	}

	attempts := 1 + balanceRetries()
	var out []byte
	var lastErr error
	for i := 0; i < attempts; i++ {
		ct, cancel := context.WithTimeout(ctx, balanceTimeout())
		out, lastErr = c.c.CallContract(ct, ethereum.CallMsg{To: &token, Data: data}, nil)
		cancel()
		if lastErr == nil {
			break
		}
		time.Sleep(time.Duration(i+1) * 200 * time.Millisecond)
	}
	if lastErr != nil {
		return nil, lastErr
	}
	vals, err := c.erc20.Unpack("allowance", out)
	if err != nil {
		return nil, err
	}
	if len(vals) != 1 {
		return nil, fmt.Errorf("unexpected allowance outputs: %d", len(vals))
	}
	b, ok := vals[0].(*big.Int)
	if !ok {
		return nil, fmt.Errorf("unexpected allowance type %T", vals[0])
	}
	return b, nil
}
