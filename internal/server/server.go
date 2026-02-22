package server

import (
    "log"
    "net/http"
    "os"

    "github.com/gin-gonic/gin"
    "github.com/joho/godotenv"
    "github.com/maoshuo1988/ctfmarket/offchain-service/internal/chain"
    "github.com/maoshuo1988/ctfmarket/offchain-service/internal/db"
    "github.com/maoshuo1988/ctfmarket/offchain-service/internal/web"
)

type Server struct {
    Engine *gin.Engine
}

func New() *Server {
    _ = godotenv.Load()

    // DB init (optional). If DB is unreachable, service still starts for demo.
    var userRepo *db.UserRepository
    var marketRepo *db.MarketRepository
    if d, err := db.Open(db.LoadConfigFromEnv()); err == nil {
        _ = d.Gorm.AutoMigrate(&db.User{}, &db.Market{})
        userRepo = db.NewUserRepository(d.Gorm)
        marketRepo = db.NewMarketRepository(d.Gorm)
    }
    web.SetUserRepo(userRepo)
    web.SetMarketRepo(marketRepo)

    // Sessions (Redis by default, fallback to memory)
    if ss, err := web.NewSessionStoreFromEnv(); err != nil {
        log.Printf("session store init failed, fallback to memory: %v", err)
    } else {
        web.SetSessionStore(ss)
    }

    // Chain RPC (optional)
    // - If RPC_URL is set: use it.
    // - Else: use a default public Sepolia RPC to make the demo "work out of the box".
    //   You can disable this behavior by setting DISABLE_DEFAULT_RPC=1.
    rpcURL := os.Getenv("RPC_URL")
    if rpcURL == "" && os.Getenv("DISABLE_DEFAULT_RPC") != "1" {
        rpcURL = "https://rpc.sepolia.org"
        log.Printf("RPC_URL not set, fallback to default sepolia rpc: %s", rpcURL)
    }
    if rpcURL != "" {
        if cc, err := chain.Dial(rpcURL); err != nil {
            log.Printf("chain dial failed: %v", err)
        } else {
            web.SetChainClient(cc)
        }
    }

    r := gin.New()
    r.Use(gin.Recovery())
    r.Use(gin.Logger())

    // templates
    r.LoadHTMLGlob("web/templates/*")

    // pages
    r.GET("/", func(c *gin.Context) {
        c.HTML(http.StatusOK, "index.html", gin.H{
            "UnifiedMarketAddress": os.Getenv("UNIFIED_MARKET"),
        })
    })

    // admin page (system operator)
    r.GET("/admin/markets", func(c *gin.Context) {
        c.HTML(http.StatusOK, "admin_markets.html", gin.H{
            "UnifiedMarketAddress": os.Getenv("UNIFIED_MARKET"),
        })
    })

    // api
    api := r.Group("/api")
    web.RegisterRoutes(api)

    return &Server{Engine: r}
}

func (s *Server) Run() {
    addr := os.Getenv("HTTP_ADDR")
    if addr == "" {
        addr = ":8080"
    }
    _ = s.Engine.Run(addr)
}
