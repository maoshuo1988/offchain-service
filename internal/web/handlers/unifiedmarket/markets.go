package unifiedmarket

import (
	"log"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/gin-gonic/gin"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/chain"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/web/handlers/wallet"
)

type Handlers struct {
	chain *chain.Client
}

func New(c *chain.Client) *Handlers {
	return &Handlers{chain: c}
}

type marketsResp struct {
	UnifiedMarket string                   `json:"unifiedMarket"`
	FromBlock     *uint64                  `json:"fromBlock,omitempty"`
	ToBlock       *uint64                  `json:"toBlock,omitempty"`
	Count         int                      `json:"count"`
	Markets       []chain.MarketCreatedEvent `json:"markets"`
}

func parseUint64Ptr(s string) (*uint64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ListMarkets lists all markets by scanning MarketCreated logs.
func (h *Handlers) ListMarkets(c *gin.Context) {
	if h.chain == nil {
		log.Printf("[unifiedMarket.markets] chain client not configured")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "chain client not configured"})
		return
	}
	um := strings.TrimSpace(os.Getenv("UnifiedMarket"))
	if !wallet.IsHexAddress(um) {
		log.Printf("[unifiedMarket.markets] invalid UNIFIED_MARKET: %q", um)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "invalid UNIFIED_MARKET"})
		return
	}

	fromU64, err := parseUint64Ptr(c.Query("fromBlock"))
	if err != nil {
		log.Printf("[unifiedMarket.markets] invalid fromBlock: %q err=%v", c.Query("fromBlock"), err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid fromBlock"})
		return
	}
	toU64, err := parseUint64Ptr(c.Query("toBlock"))
	if err != nil {
		log.Printf("[unifiedMarket.markets] invalid toBlock: %q err=%v", c.Query("toBlock"), err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid toBlock"})
		return
	}

	var fromBI *big.Int
	var toBI *big.Int
	if fromU64 != nil {
		fromBI = new(big.Int).SetUint64(*fromU64)
	}
	if toU64 != nil {
		toBI = new(big.Int).SetUint64(*toU64)
	}

	started := time.Now()
	items, err := h.chain.ListMarketCreated(c.Request.Context(), common.HexToAddress(um), fromBI, toBI)
	if err != nil {
		log.Printf("[unifiedMarket.markets] list failed: um=%s from=%v to=%v dur=%s err=%v", strings.ToLower(um), fromU64, toU64, time.Since(started), err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "rpc call failed"})
		return
	}

	c.JSON(http.StatusOK, marketsResp{
		UnifiedMarket: strings.ToLower(um),
		FromBlock:     fromU64,
		ToBlock:       toU64,
		Count:         len(items),
		Markets:       items,
	})
}
