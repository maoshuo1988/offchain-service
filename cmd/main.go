package main

import (
    "log"
    "os"
    "path/filepath"

    "github.com/joho/godotenv"
    "github.com/maoshuo1988/ctfmarket/offchain-service/internal/server"
)

func main() {
    // Load env from repo root (../.env) first so that a single .env
    // can be shared by both CTFMarket and offchain-service.
    // This also allows injecting Go proxy settings (GOPROXY/GOSUMDB/...) from .env.
    if wd, err := os.Getwd(); err == nil {
        rootEnv := filepath.Clean(filepath.Join(wd, "..", ".env"))
        if _, err := os.Stat(rootEnv); err == nil {
            if err := godotenv.Overload(rootEnv); err != nil {
                log.Printf("load env failed: %v", err)
            }
        }
    }

    s := server.New()
    s.Run()
}
