package admin

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/gin-gonic/gin"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/chain"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/db"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/web/handlers/auth"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/web/handlers/wallet"
)

type Handlers struct {
	auth       *auth.Handlers
	chain      *chain.Client
	marketRepo *db.MarketRepository
}

func New(a *auth.Handlers, c *chain.Client) *Handlers {
	return &Handlers{auth: a, chain: c}
}

func (h *Handlers) SetMarketRepo(r *db.MarketRepository) {
	h.marketRepo = r
}

type createMarketReq struct {
	QuestionText     string `json:"questionText"`
	InitialLiquidity string `json:"initialLiquidity"`
}

type createMarketResp struct {
	TxHash        string `json:"txHash"`
	BlockNumber   uint64 `json:"blockNumber"`
	MarketID      string `json:"marketId"`
	QuestionID    string `json:"questionId"`
	ConditionID   string `json:"conditionId"`
	Maker         string `json:"maker"`
	CreatedBy     string `json:"createdBy"`
	UnifiedMarket string `json:"unifiedMarket"`
}

// CreateMarket uses server-side operator key to broadcast UnifiedMarket.createMarket.
func (h *Handlers) CreateMarket(c *gin.Context) {
	createdBy, ok := h.auth.RequireLoginAddress(c)
	if !ok {
		return
	}
	if h.chain == nil {
		log.Printf("[admin.createMarket] chain client not configured: createdBy=%s", strings.ToLower(createdBy))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "chain client not configured"})
		return
	}

	var req createMarketReq
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[admin.createMarket] bad json: err=%v createdBy=%s", err, strings.ToLower(createdBy))
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad json"})
		return
	}
	req.QuestionText = strings.TrimSpace(req.QuestionText)
	req.InitialLiquidity = strings.TrimSpace(req.InitialLiquidity)
	if req.QuestionText == "" {
		log.Printf("[admin.createMarket] missing questionText: createdBy=%s", strings.ToLower(createdBy))
		c.JSON(http.StatusBadRequest, gin.H{"error": "questionText required"})
		return
	}
	if req.InitialLiquidity == "" {
		log.Printf("[admin.createMarket] missing initialLiquidity: createdBy=%s", strings.ToLower(createdBy))
		c.JSON(http.StatusBadRequest, gin.H{"error": "initialLiquidity required"})
		return
	}

	um := strings.TrimSpace(os.Getenv("UnifiedMarket"))
	if !wallet.IsHexAddress(um) {
		log.Printf("[admin.createMarket] invalid UNIFIED_MARKET: %q", um)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "invalid UNIFIED_MARKET"})
		return
	}

	pkHex := strings.TrimSpace(os.Getenv("OPERATOR_PRIVATE_KEY"))
	if pkHex == "" {
		pkHex = strings.TrimSpace(os.Getenv("PRIVATE_KEY"))
	}
	if pkHex == "" {
		log.Printf("[admin.createMarket] missing OPERATOR_PRIVATE_KEY/PRIVATE_KEY: createdBy=%s", strings.ToLower(createdBy))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "missing OPERATOR_PRIVATE_KEY"})
		return
	}

	started := time.Now()
	res, err := h.chain.CreateMarketAndWait(
		c.Request.Context(),
		pkHex,
		common.HexToAddress(um),
		req.QuestionText,
		req.InitialLiquidity,
	)
	if err != nil {
		if ia, ok := err.(*chain.ErrInsufficientAllowance); ok {
			log.Printf("[admin.createMarket] insufficient allowance: %v", ia)
			c.JSON(http.StatusBadRequest, gin.H{
				"error":     "insufficient allowance",
				"collateral": strings.ToLower(ia.Collateral.Hex()),
				"owner":      strings.ToLower(ia.Owner.Hex()),
				"spender":    strings.ToLower(ia.Spender.Hex()),
				"have":       ia.Have.String(),
				"need":       ia.Need.String(),
			})
			return
		}
		log.Printf("[admin.createMarket] failed: um=%s q=%q liq=%s dur=%s err=%v", strings.ToLower(um), req.QuestionText, req.InitialLiquidity, time.Since(started), err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "tx failed"})
		return
	}

	if h.marketRepo != nil {
		m := &db.Market{
			ID:               strings.ToLower(res.MarketID.Hex()),
			QuestionText:     req.QuestionText,
			InitialLiquidity: req.InitialLiquidity,
			QuestionID:       strings.ToLower(res.QuestionID.Hex()),
			ConditionID:      strings.ToLower(res.ConditionID.Hex()),
			UnifiedMarket:    strings.ToLower(um),
			CollateralToken:  strings.ToLower(res.CollateralToken.Hex()),
			Oracle:           strings.ToLower(res.Oracle.Hex()),
			TxHash:           strings.ToLower(res.TxHash.Hex()),
			BlockNumber:      res.BlockNumber,
			Maker:            strings.ToLower(res.Maker.Hex()),
			CreatedBy:        strings.ToLower(createdBy),
		}
		if err := h.marketRepo.Create(c.Request.Context(), m); err != nil {
			log.Printf("[admin.createMarket] persist failed: tx=%s err=%v", strings.ToLower(res.TxHash.Hex()), err)
		}
	} else {
		log.Printf("[admin.createMarket] db not configured, skip persist: tx=%s", strings.ToLower(res.TxHash.Hex()))
	}

	c.JSON(http.StatusOK, createMarketResp{
		TxHash:        strings.ToLower(res.TxHash.Hex()),
		BlockNumber:   res.BlockNumber,
		MarketID:      strings.ToLower(res.MarketID.Hex()),
		QuestionID:    strings.ToLower(res.QuestionID.Hex()),
		ConditionID:   strings.ToLower(res.ConditionID.Hex()),
		Maker:         strings.ToLower(res.Maker.Hex()),
		CreatedBy:     strings.ToLower(createdBy),
		UnifiedMarket: strings.ToLower(um),
	})
}

func (h *Handlers) ListMarkets(c *gin.Context) {
	_, ok := h.auth.RequireLoginAddress(c)
	if !ok {
		return
	}
	if h.marketRepo == nil {
		log.Printf("[admin.listMarkets] db not configured")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "db not configured"})
		return
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(c.Query("limit")))
	items, err := h.marketRepo.ListNewest(c.Request.Context(), limit)
	if err != nil {
		log.Printf("[admin.listMarkets] db query failed: limit=%d err=%v", limit, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db query failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"markets": items})
}
