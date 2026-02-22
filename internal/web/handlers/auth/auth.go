package auth

import (
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/gin-gonic/gin"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/db"
)

const (
	nonceTTL      = 5 * time.Minute
	sessionTTL    = 24 * time.Hour
	sessionCookie = "sid"
)

func isHexAddress(addr string) bool {
	return common.IsHexAddress(addr)
}

// BuildLoginMessage returns a message suitable for MetaMask personal_sign.
// Keep it stable so frontend and backend match.
func BuildLoginMessage(address, nonce string) string {
	return fmt.Sprintf(
		"CTFMarket Login\n\nAddress: %s\nNonce: %s\n\nSign this message to authenticate.",
		strings.ToLower(address),
		nonce,
	)
}

// RecoverAddressFromPersonalSign recovers the signer address from a MetaMask personal_sign signature.
// Signature is a 65-byte hex string with 0x prefix.
func RecoverAddressFromPersonalSign(message, sigHex string) (string, error) {
	sig, err := decodeHex(sigHex)
	if err != nil {
		return "", err
	}
	if len(sig) != 65 {
		return "", errors.New("signature must be 65 bytes")
	}
	// MetaMask returns v as 27/28 sometimes; go-ethereum expects 0/1.
	if sig[64] >= 27 {
		sig[64] -= 27
	}
	if sig[64] != 0 && sig[64] != 1 {
		return "", errors.New("invalid recovery id")
	}

	hash := accountsTextHash([]byte(message))
	pub, err := crypto.SigToPub(hash, sig)
	if err != nil {
		return "", err
	}
	addr := crypto.PubkeyToAddress(*pub)
	return strings.ToLower(addr.Hex()), nil
}

// EIP-191: keccak256("\x19Ethereum Signed Message:\n" + len(message) + message)
func accountsTextHash(data []byte) []byte {
	prefix := fmt.Sprintf("\x19Ethereum Signed Message:\n%d", len(data))
	return crypto.Keccak256([]byte(prefix), data)
}

func decodeHex(s string) ([]byte, error) {
	s = strings.TrimPrefix(s, "0x")
	if len(s)%2 == 1 {
		s = "0" + s
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, err
	}
	return b, nil
}

type SessionStore interface {
	New(address string) (sid string, err error)
	Save(sid string, address string, ttl time.Duration) error
	Get(sid string) (address string, ok bool, err error)
	Delete(sid string) error
}

type NonceStore interface {
	Issue(address string, ttl time.Duration) string
	Consume(address string) (string, bool)
}

type Handlers struct {
	nonces   NonceStore
	sessions SessionStore
	userRepo *db.UserRepository
}

func New(nonces NonceStore, sessions SessionStore) *Handlers {
	return &Handlers{nonces: nonces, sessions: sessions}
}

func (h *Handlers) SetUserRepo(r *db.UserRepository) {
	h.userRepo = r
}

type nonceResp struct {
	Address string `json:"address"`
	Nonce   string `json:"nonce"`
	Message string `json:"message"`
}

func (h *Handlers) GetNonce(c *gin.Context) {
	address := c.Query("address")
	if !isHexAddress(address) {
		log.Printf("[auth.nonce] invalid address: %q from=%s", address, c.ClientIP())
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid address"})
		return
	}
	nonce := h.nonces.Issue(address, nonceTTL)
	msg := BuildLoginMessage(address, nonce)
	c.JSON(http.StatusOK, nonceResp{Address: strings.ToLower(address), Nonce: nonce, Message: msg})
}

type loginReq struct {
	Address   string `json:"address"`
	Signature string `json:"signature"`
}

func (h *Handlers) Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[auth.login] bad json: err=%v from=%s", err, c.ClientIP())
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad json"})
		return
	}
	if !isHexAddress(req.Address) {
		log.Printf("[auth.login] invalid address: %q from=%s", req.Address, c.ClientIP())
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid address"})
		return
	}

	nonce, ok := h.nonces.Consume(req.Address)
	if !ok {
		log.Printf("[auth.login] nonce missing/expired: addr=%s from=%s", strings.ToLower(req.Address), c.ClientIP())
		c.JSON(http.StatusUnauthorized, gin.H{"error": "nonce missing or expired"})
		return
	}

	msg := BuildLoginMessage(req.Address, nonce)
	recovered, err := RecoverAddressFromPersonalSign(msg, req.Signature)
	if err != nil {
		log.Printf("[auth.login] recover failed: addr=%s err=%v from=%s", strings.ToLower(req.Address), err, c.ClientIP())
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid signature"})
		return
	}
	if strings.ToLower(recovered) != strings.ToLower(req.Address) {
		log.Printf("[auth.login] signature mismatch: recovered=%s want=%s from=%s", strings.ToLower(recovered), strings.ToLower(req.Address), c.ClientIP())
		c.JSON(http.StatusUnauthorized, gin.H{"error": "signature mismatch"})
		return
	}

	sid, err := h.sessions.New(req.Address)
	if err != nil {
		log.Printf("[auth.login] session new failed: addr=%s err=%v", strings.ToLower(req.Address), err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "session create failed"})
		return
	}
	if err := h.sessions.Save(sid, req.Address, sessionTTL); err != nil {
		log.Printf("[auth.login] session save failed: addr=%s sid=%s err=%v", strings.ToLower(req.Address), sid, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "session save failed"})
		return
	}
	c.SetCookie(sessionCookie, sid, int(sessionTTL.Seconds()), "/", "", false, true)

	if h.userRepo != nil {
		_, _ = h.userRepo.UpsertLogin(c.Request.Context(), req.Address, time.Now().UTC())
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "address": strings.ToLower(req.Address)})
}

func (h *Handlers) Me(c *gin.Context) {
	sid, err := c.Cookie(sessionCookie)
	if err != nil || sid == "" {
		log.Printf("[auth.me] missing cookie: err=%v from=%s", err, c.ClientIP())
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not logged in"})
		return
	}
	addr, ok, err := h.sessions.Get(sid)
	if err != nil {
		log.Printf("[auth.me] session lookup failed: sid=%s err=%v", sid, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "session lookup failed"})
		return
	}
	if !ok {
		log.Printf("[auth.me] invalid session: sid=%s", sid)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid session"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"address": addr})
}

func (h *Handlers) Logout(c *gin.Context) {
	sid, _ := c.Cookie(sessionCookie)
	if sid != "" {
		_ = h.sessions.Delete(sid)
	}
	c.SetCookie(sessionCookie, "", -1, "/", "", false, true)
	c.Status(http.StatusNoContent)
}

func (h *Handlers) RequireLoginAddress(c *gin.Context) (string, bool) {
	sid, err := c.Cookie(sessionCookie)
	if err != nil || sid == "" {
		log.Printf("[auth.require] missing cookie: err=%v from=%s", err, c.ClientIP())
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not logged in"})
		return "", false
	}
	addr, ok, err := h.sessions.Get(sid)
	if err != nil {
		log.Printf("[auth.require] session lookup failed: sid=%s err=%v", sid, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "session lookup failed"})
		return "", false
	}
	if !ok {
		log.Printf("[auth.require] invalid session: sid=%s", sid)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid session"})
		return "", false
	}
	return addr, true
}
