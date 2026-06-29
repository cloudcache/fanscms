package auth

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"cms/internal/config"

	"github.com/redis/go-redis/v9"
)

// TokenStore persists refresh tokens and a revocation blacklist. Two backends are
// provided: an in-process map (single-instance / local dev) and Redis (multi-instance
// deployments, survives restarts, supports TTL-based expiry). The backend is chosen at
// startup from cache config, falling back to memory if Redis is unavailable.
type TokenStore interface {
	// SaveRefresh stores a refresh token with the given lifetime.
	SaveRefresh(ctx context.Context, token string, data RefreshTokenData, ttl time.Duration) error
	// GetRefresh returns the token data; found is false when the token is absent/expired.
	GetRefresh(ctx context.Context, token string) (data RefreshTokenData, found bool, err error)
	// DeleteRefresh removes a refresh token.
	DeleteRefresh(ctx context.Context, token string) error
	// Blacklist marks a token as revoked for the given lifetime.
	Blacklist(ctx context.Context, token string, ttl time.Duration) error
	// IsBlacklisted reports whether a token has been revoked.
	IsBlacklisted(ctx context.Context, token string) (bool, error)
	// Backend names the active backend ("redis" | "memory") for logging.
	Backend() string
}

// NewTokenStore selects the token store backend from cache config. When
// cache.driver == "redis" and the server can reach Redis, it uses Redis; otherwise it
// logs a warning and falls back to the in-memory store so local/dev (no Redis) still works.
func NewTokenStore(cfg *config.Config) TokenStore {
	if cfg != nil && cfg.Cache.Driver == "redis" && cfg.Cache.Redis.Addr != "" {
		client := redis.NewClient(&redis.Options{Addr: cfg.Cache.Redis.Addr})
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := client.Ping(ctx).Err(); err != nil {
			log.Printf("[auth] cache.driver=redis but Redis ping failed (%v) — falling back to in-memory token store; refresh tokens will not be shared across instances or survive restarts", err)
			_ = client.Close()
			return newMemoryTokenStore()
		}
		log.Printf("[auth] using Redis token store at %s", cfg.Cache.Redis.Addr)
		return newRedisTokenStore(client)
	}
	return newMemoryTokenStore()
}

// ─────────────────────────────────────────────────────────────────────────────
// In-memory backend
// ─────────────────────────────────────────────────────────────────────────────

type memoryTokenStore struct {
	mu            sync.RWMutex
	refreshTokens map[string]RefreshTokenData
	blacklist     map[string]time.Time // token -> expiry (for lazy GC)
}

func newMemoryTokenStore() *memoryTokenStore {
	return &memoryTokenStore{
		refreshTokens: make(map[string]RefreshTokenData),
		blacklist:     make(map[string]time.Time),
	}
}

func (m *memoryTokenStore) Backend() string { return "memory" }

func (m *memoryTokenStore) SaveRefresh(_ context.Context, token string, data RefreshTokenData, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshTokens[token] = data
	return nil
}

func (m *memoryTokenStore) GetRefresh(_ context.Context, token string) (RefreshTokenData, bool, error) {
	m.mu.RLock()
	data, ok := m.refreshTokens[token]
	m.mu.RUnlock()
	if !ok {
		return RefreshTokenData{}, false, nil
	}
	return data, true, nil
}

func (m *memoryTokenStore) DeleteRefresh(_ context.Context, token string) error {
	m.mu.Lock()
	delete(m.refreshTokens, token)
	m.mu.Unlock()
	return nil
}

func (m *memoryTokenStore) Blacklist(_ context.Context, token string, ttl time.Duration) error {
	m.mu.Lock()
	m.blacklist[token] = time.Now().Add(ttl)
	// Opportunistic GC of expired blacklist entries to bound memory growth.
	now := time.Now()
	for t, exp := range m.blacklist {
		if now.After(exp) {
			delete(m.blacklist, t)
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *memoryTokenStore) IsBlacklisted(_ context.Context, token string) (bool, error) {
	m.mu.RLock()
	exp, ok := m.blacklist[token]
	m.mu.RUnlock()
	if !ok {
		return false, nil
	}
	return time.Now().Before(exp), nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Redis backend
// ─────────────────────────────────────────────────────────────────────────────

const (
	redisRefreshPrefix   = "auth:refresh:"
	redisBlacklistPrefix = "auth:bl:"
)

type redisTokenStore struct {
	client *redis.Client
}

func newRedisTokenStore(client *redis.Client) *redisTokenStore {
	return &redisTokenStore{client: client}
}

func (r *redisTokenStore) Backend() string { return "redis" }

func (r *redisTokenStore) SaveRefresh(ctx context.Context, token string, data RefreshTokenData, ttl time.Duration) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, redisRefreshPrefix+token, raw, ttl).Err()
}

func (r *redisTokenStore) GetRefresh(ctx context.Context, token string) (RefreshTokenData, bool, error) {
	raw, err := r.client.Get(ctx, redisRefreshPrefix+token).Bytes()
	if err == redis.Nil {
		return RefreshTokenData{}, false, nil
	}
	if err != nil {
		return RefreshTokenData{}, false, err
	}
	var data RefreshTokenData
	if err := json.Unmarshal(raw, &data); err != nil {
		return RefreshTokenData{}, false, err
	}
	return data, true, nil
}

func (r *redisTokenStore) DeleteRefresh(ctx context.Context, token string) error {
	return r.client.Del(ctx, redisRefreshPrefix+token).Err()
}

func (r *redisTokenStore) Blacklist(ctx context.Context, token string, ttl time.Duration) error {
	return r.client.Set(ctx, redisBlacklistPrefix+token, "1", ttl).Err()
}

func (r *redisTokenStore) IsBlacklisted(ctx context.Context, token string) (bool, error) {
	n, err := r.client.Exists(ctx, redisBlacklistPrefix+token).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
