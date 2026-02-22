package wallet

import (
	"log"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/gin-gonic/gin"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/chain"
	authh "github.com/maoshuo1988/ctfmarket/offchain-service/internal/web/handlers/auth"
)

type Handlers struct {
	auth  *authh.Handlers
	chain *chain.Client
}

func New(a *authh.Handlers, c *chain.Client) *Handlers {
	return &Handlers{auth: a, chain: c}
}

type balanceResp struct {
	Token   string `json:"token"`
	Address string `json:"address"`
	Balance string `json:"balance"` // uint256 as base-10 string
}

// GetMockERC20Balance returns Sepolia MockERC20 balance for current logged-in address.
func (h *Handlers) GetMockERC20Balance(c *gin.Context) {
	addr, ok := h.auth.RequireLoginAddress(c)
	if !ok {
		return
	}

	if h.chain == nil {
		log.Printf("[mockerc20.balance] chain client not configured")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "chain client not configured"})
		return
	}

	tokenHex := strings.TrimSpace(os.Getenv("MockERC20"))
	if tokenHex == "" {
		// default from README
		tokenHex = "0x3e3a6c0190dd91e0b5d0729cea8a92c22d7465d6"
	}
	if !IsHexAddress(tokenHex) {
		log.Printf("[mockerc20.balance] invalid MOCK_ERC20: %q", tokenHex)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "invalid MOCK_ERC20 address"})
		return
	}

	started := time.Now()
	b, err := h.chain.BalanceOf(c.Request.Context(), common.HexToAddress(tokenHex), common.HexToAddress(addr))
	if err != nil {
		log.Printf(
			"[mockerc20.balance] rpc call failed: token=%s owner=%s dur=%s err=%v",
			strings.ToLower(tokenHex),
			strings.ToLower(addr),
			time.Since(started).String(),
			err,
		)
		c.JSON(http.StatusBadGateway, gin.H{"error": "rpc call failed"})
		return
	}
	if b == nil {
		b = big.NewInt(0)
	}
	c.JSON(http.StatusOK, balanceResp{Token: strings.ToLower(tokenHex), Address: strings.ToLower(addr), Balance: b.String()})
}
