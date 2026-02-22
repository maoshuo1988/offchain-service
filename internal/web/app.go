package web

import (
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/chain"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/db"
)

// 说明：这些变量在旧版 handlers.go 中声明。
// 本次重构把 handler 按领域拆到 internal/web/handlers/*，但 wiring 仍需要这些依赖。
// 因此集中放到 app.go 里，给 routes.go 使用。

var nonces = newNonceStore()
var sessions SessionStore = newMemorySessionStore()

var userRepo *db.UserRepository
var marketRepo *db.MarketRepository

// chainClient is optional; if nil or rpc is not configured, endpoints will error.
var chainClient *chain.Client

// SetSessionStore allows server/tests to inject a session store (e.g. Redis).
func SetSessionStore(s SessionStore) {
	if s == nil {
		return
	}
	sessions = s
}

// SetChainClient allows server/tests to inject an Ethereum RPC client.
func SetChainClient(c *chain.Client) {
	chainClient = c
}

// SetUserRepo allows server to inject persistence layer.
// If nil, login works but won't be persisted.
func SetUserRepo(r *db.UserRepository) {
	userRepo = r
}

// SetMarketRepo allows server to inject persistence layer for markets.
// If nil, admin create will still broadcast tx but won't be persisted.
func SetMarketRepo(r *db.MarketRepository) {
	marketRepo = r
}
 
// SessionCookie must stay in the `web` package because legacy tests under
// internal/web still reference it directly.
const SessionCookie = "sid"

// Backward-compat for older tests in this package.
const sessionCookie = SessionCookie
