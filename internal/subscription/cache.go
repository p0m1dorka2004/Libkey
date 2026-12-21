package subscription

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache interface {
	Get(ctx context.Context, userID, categoryID string) (AccessResult, bool)
	Set(ctx context.Context, userID, categoryID string, res AccessResult)
}

type RedisCache struct {
	rdb *redis.Client
	log *slog.Logger
}

func NewRedisCache(rdb *redis.Client, log *slog.Logger) *RedisCache {
	if log == nil {
		log = slog.Default()
	}
	return &RedisCache{rdb: rdb, log: log}
}

func accessKey(userID, categoryID string) string {
	return fmt.Sprintf("access:%s:%s", userID, categoryID)
}

func (c *RedisCache) Get(ctx context.Context, userID, categoryID string) (AccessResult, bool) {
	data, err := c.rdb.Get(ctx, accessKey(userID, categoryID)).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			c.log.Warn("redis get failed", "err", err)
		}
		return AccessResult{}, false
	}

	var res AccessResult
	if err := json.Unmarshal(data, &res); err != nil {
		c.log.Warn("redis unmarshal failed", "err", err)
		return AccessResult{}, false
	}
	return res, true
}

func (c *RedisCache) Set(ctx context.Context, userID, categoryID string, res AccessResult) {
	ttl := time.Until(time.Unix(res.ExpiresAtUnix, 0))
	if ttl > 5*time.Minute {
		ttl = 5 * time.Minute
	}
	if ttl <= 0 {
		return
	}

	data, err := json.Marshal(res)
	if err != nil {
		c.log.Warn("redis marshal failed", "err", err)
		return
	}
	if err := c.rdb.Set(ctx, accessKey(userID, categoryID), data, ttl).Err(); err != nil {
		c.log.Warn("redis set failed", "err", err)
	}
}
