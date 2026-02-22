package chain

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

// UnifiedMarketABI is a minimal ABI for creating markets and reading MarketCreated events.
const UnifiedMarketABI = `[
	{"inputs":[],"name":"collateralToken","outputs":[{"internalType":"address","name":"","type":"address"}],"stateMutability":"view","type":"function"},
	{"inputs":[
		{"internalType":"string","name":"questionText","type":"string"},
		{"internalType":"uint256","name":"initialLiquidity","type":"uint256"}
	],"name":"createMarket","outputs":[
		{"internalType":"bytes32","name":"marketId","type":"bytes32"},
		{"internalType":"bytes32","name":"questionId","type":"bytes32"},
		{"internalType":"bytes32","name":"conditionId","type":"bytes32"}
	],"stateMutability":"nonpayable","type":"function"},
	{"anonymous":false,"inputs":[
		{"indexed":true,"internalType":"bytes32","name":"marketId","type":"bytes32"},
		{"indexed":true,"internalType":"bytes32","name":"questionId","type":"bytes32"},
		{"indexed":true,"internalType":"bytes32","name":"conditionId","type":"bytes32"},
		{"indexed":false,"internalType":"address","name":"maker","type":"address"}
	],"name":"MarketCreated","type":"event"}
]`

type MarketCreatedEvent struct {
	MarketID   common.Hash    `json:"marketId"`
	QuestionID common.Hash    `json:"questionId"`
	ConditionID common.Hash   `json:"conditionId"`
	Maker      common.Address `json:"maker"`
	BlockNumber uint64        `json:"blockNumber"`
	TxHash     common.Hash    `json:"txHash"`
}

func ParseUnifiedMarketABI() (abi.ABI, error) {
	return abi.JSON(strings.NewReader(UnifiedMarketABI))
}

// ListMarketCreated fetches MarketCreated events from chain logs.
// fromBlock/toBlock are optional. If nil, it defaults to a recent window to keep things fast on public RPC.
func (c *Client) ListMarketCreated(ctx context.Context, unifiedMarket common.Address, fromBlock *big.Int, toBlock *big.Int) ([]MarketCreatedEvent, error) {
	if c == nil {
		return nil, errors.New("nil chain client")
	}
	parsed, err := ParseUnifiedMarketABI()
	if err != nil {
		return nil, err
	}
	evt := parsed.Events["MarketCreated"]

	// Default to last ~200k blocks if not specified.
	// This avoids querying from genesis on public RPC.
	if fromBlock == nil && toBlock == nil {
		// leave toBlock nil (latest), and set fromBlock to 0 is too heavy.
		// We'll set a conservative recent range by asking latest block number.
		h, err := c.ec.BlockNumber(ctx)
		if err == nil {
			if h > 200_000 {
				fromBlock = new(big.Int).SetUint64(h - 200_000)
			} else {
				fromBlock = big.NewInt(0)
			}
		}
	}

	q := ethereum.FilterQuery{
		FromBlock: fromBlock,
		ToBlock:   toBlock,
		Addresses: []common.Address{unifiedMarket},
		Topics:    [][]common.Hash{{evt.ID}},
	}

	ct, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	logs, err := c.FilterLogs(ct, q)
	if err != nil {
		return nil, err
	}

	out := make([]MarketCreatedEvent, 0, len(logs))
	for _, lg := range logs {
		// indexed: marketId, questionId, conditionId
		if len(lg.Topics) < 4 {
			continue
		}
		// non-indexed: maker in data
		var decoded struct {
			Maker common.Address
		}
		if err := parsed.UnpackIntoInterface(&decoded, "MarketCreated", lg.Data); err != nil {
			continue
		}
		out = append(out, MarketCreatedEvent{
			MarketID:      common.BytesToHash(lg.Topics[1].Bytes()),
			QuestionID:    common.BytesToHash(lg.Topics[2].Bytes()),
			ConditionID:   common.BytesToHash(lg.Topics[3].Bytes()),
			Maker:         decoded.Maker,
			BlockNumber:   lg.BlockNumber,
			TxHash:        lg.TxHash,
		})
	}
	return out, nil
}
