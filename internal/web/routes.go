package web

import (
    "github.com/gin-gonic/gin"
    adminh "github.com/maoshuo1988/ctfmarket/offchain-service/internal/web/handlers/admin"
    authh "github.com/maoshuo1988/ctfmarket/offchain-service/internal/web/handlers/auth"
    umh "github.com/maoshuo1988/ctfmarket/offchain-service/internal/web/handlers/unifiedmarket"
    walleth "github.com/maoshuo1988/ctfmarket/offchain-service/internal/web/handlers/wallet"
)

func RegisterRoutes(rg *gin.RouterGroup) {
    // wire auth
    authHandlers := authh.New(nonces, sessions)
    authHandlers.SetUserRepo(userRepo)

    // wire others
    adminHandlers := adminh.New(authHandlers, chainClient)
    adminHandlers.SetMarketRepo(marketRepo)

    umHandlers := umh.New(chainClient)
    walletHandlers := walleth.New(authHandlers, chainClient)

    // auth
    rg.GET("/auth/nonce", authHandlers.GetNonce)
    rg.POST("/auth/login", authHandlers.Login)
    rg.GET("/auth/me", authHandlers.Me)
    rg.POST("/auth/logout", authHandlers.Logout)

    // chain
    rg.GET("/wallet/mockerc20/balance", walletHandlers.GetMockERC20Balance)
    rg.GET("/unifiedmarket/markets", umHandlers.ListMarkets)

    // admin (template C)
    rg.POST("/admin/markets", adminHandlers.CreateMarket)
    rg.GET("/admin/markets", adminHandlers.ListMarkets)
}
