package web

import (
    "context"
    "crypto/rand"
    "errors"
    "encoding/hex"
    "fmt"
    "os"
    "strings"
    "sync"
    "time"

    "github.com/redis/go-redis/v9"
)

type nonceEntry struct {
    Nonce     string
    ExpiresAt time.Time
}

type nonceStore struct {
    mu sync.Mutex
    m  map[string]nonceEntry // address(lowercase) -> nonce
}

func newNonceStore() *nonceStore {
    return &nonceStore{m: make(map[string]nonceEntry)}
}

func (s *nonceStore) Issue(address string, ttl time.Duration) string {
    s.mu.Lock()
    defer s.mu.Unlock()
    addr := strings.ToLower(address)
    b := make([]byte, 16)
    _, _ = rand.Read(b)
    nonce := hex.EncodeToString(b)
    s.m[addr] = nonceEntry{Nonce: nonce, ExpiresAt: time.Now().Add(ttl)}
    return nonce
}

func (s *nonceStore) Consume(address string) (string, bool) {
    s.mu.Lock()
    defer s.mu.Unlock()
    addr := strings.ToLower(address)
    e, ok := s.m[addr]
    if !ok {
        return "", false
    }
    if time.Now().After(e.ExpiresAt) {
        delete(s.m, addr)
        return "", false
    }
    delete(s.m, addr)
    return e.Nonce, true
}

// SessionStore defines the contract for managing login sessions.
// Key points:
// - New(address) returns a session id.
// - Save(sid, address, ttl) persists it.
// - Get(sid) returns address.
// - Delete(sid) removes it.
type SessionStore interface {
    New(address string) (sid string, err error)
    Save(sid string, address string, ttl time.Duration) error
    Get(sid string) (address string, ok bool, err error)
    Delete(sid string) error
}

type memorySessionStore struct {
    mu sync.Mutex
    m  map[string]memSessionEntry // sessionID -> entry
}

type memSessionEntry struct {
    Address   string
    ExpiresAt time.Time
}

func newMemorySessionStore() *memorySessionStore {
    return &memorySessionStore{m: make(map[string]memSessionEntry)}
}

func (s *memorySessionStore) New(address string) (string, error) {
    b := make([]byte, 24)
    _, _ = rand.Read(b)
    sid := hex.EncodeToString(b)
    return sid, nil
}

func (s *memorySessionStore) Save(sid string, address string, ttl time.Duration) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    s.m[sid] = memSessionEntry{Address: strings.ToLower(address), ExpiresAt: time.Now().Add(ttl)}
    return nil
}

func (s *memorySessionStore) Get(sid string) (string, bool, error) {
    s.mu.Lock()
    defer s.mu.Unlock()
    v, ok := s.m[sid]
    if !ok {
        return "", false, nil
    }
    if time.Now().After(v.ExpiresAt) {
        delete(s.m, sid)
        return "", false, nil
    }
    return v.Address, true, nil
}

func (s *memorySessionStore) Delete(sid string) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    delete(s.m, sid)
    return nil
}

type redisSessionStore struct {
    rdb    *redis.Client
    prefix string
}

// NewRedisSessionStore creates a Redis-backed session store.
// The Redis key is: <prefix><sid> => <lower(address)> with EX ttl.
func NewRedisSessionStore(rdb *redis.Client, prefix string) SessionStore {
    if prefix == "" {
        prefix = "sess:"
    }
    return &redisSessionStore{rdb: rdb, prefix: prefix}
}

func (s *redisSessionStore) key(sid string) string {
    return s.prefix + sid
}

func (s *redisSessionStore) New(address string) (string, error) {
    b := make([]byte, 24)
    _, _ = rand.Read(b)
    sid := hex.EncodeToString(b)
    return sid, nil
}

func (s *redisSessionStore) Save(sid string, address string, ttl time.Duration) error {
    ctx := contextWithTimeout()
    defer ctx.cancel()
    return s.rdb.Set(ctx.ctx, s.key(sid), strings.ToLower(address), ttl).Err()
}

func (s *redisSessionStore) Get(sid string) (string, bool, error) {
    ctx := contextWithTimeout()
    defer ctx.cancel()
    val, err := s.rdb.Get(ctx.ctx, s.key(sid)).Result()
    if err == nil {
        return val, true, nil
    }
    if errors.Is(err, redis.Nil) {
        return "", false, nil
    }
    return "", false, err
}

func (s *redisSessionStore) Delete(sid string) error {
    ctx := contextWithTimeout()
    defer ctx.cancel()
    return s.rdb.Del(ctx.ctx, s.key(sid)).Err()
}

type ctxWithCancel struct {
    ctx    context.Context
    cancel func()
}

func contextWithTimeout() ctxWithCancel {
    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
    return ctxWithCancel{ctx: ctx, cancel: cancel}
}

// NewSessionStoreFromEnv builds a SessionStore based on env:
// - SESSION_STORE=redis|memory (default: redis)
// - REDIS_ADDR, REDIS_PASSWORD, REDIS_DB
// - SESSION_PREFIX (default sess:)
func NewSessionStoreFromEnv() (SessionStore, error) {
    store := strings.ToLower(strings.TrimSpace(os.Getenv("SESSION_STORE")))
    if store == "" {
        store = "redis"
    }
    if store == "memory" {
        return newMemorySessionStore(), nil
    }
    if store != "redis" {
        return nil, fmt.Errorf("unsupported SESSION_STORE=%q", store)
    }

    addr := strings.TrimSpace(os.Getenv("REDIS_ADDR"))
    if addr == "" {
        addr = "127.0.0.1:6379"
    }
    password := os.Getenv("REDIS_PASSWORD")
    dbIndex := 0
    if v := strings.TrimSpace(os.Getenv("REDIS_DB")); v != "" {
        _, _ = fmt.Sscanf(v, "%d", &dbIndex)
    }
    prefix := strings.TrimSpace(os.Getenv("SESSION_PREFIX"))

    rdb := redis.NewClient(&redis.Options{Addr: addr, Password: password, DB: dbIndex})
    ctx := contextWithTimeout()
    defer ctx.cancel()
    if err := rdb.Ping(ctx.ctx).Err(); err != nil {
        return nil, fmt.Errorf("redis ping failed: %w", err)
    }
    return NewRedisSessionStore(rdb, prefix), nil
}
