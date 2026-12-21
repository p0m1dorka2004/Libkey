package subscription

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRedisCacheSetGet(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	cache := NewRedisCache(rdb, nil)

	if _, ok := cache.Get(ctx, "42", "classic"); ok {
		t.Fatal("expected cache miss")
	}

	exp := time.Now().Add(2 * time.Minute).Unix()
	want := AccessResult{Allowed: true, ExpiresAtUnix: exp, Reason: "active"}
	cache.Set(ctx, "42", "classic", want)

	got, ok := cache.Get(ctx, "42", "classic")
	if !ok {
		t.Fatal("expected cache hit")
	}
	if got != want {
		t.Fatalf("want %+v, got %+v", want, got)
	}

	ttl := mr.TTL("access:42:classic")
	if ttl <= 0 || ttl > 5*time.Minute {
		t.Fatalf("unexpected ttl: %v", ttl)
	}
}

func TestRedisCacheTTLCapped(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	cache := NewRedisCache(rdb, nil)

	exp := time.Now().Add(10 * 24 * time.Hour).Unix()
	cache.Set(ctx, "42", "classic", AccessResult{Allowed: true, ExpiresAtUnix: exp, Reason: "active"})

	ttl := mr.TTL("access:42:classic")
	if ttl <= 0 || ttl > 5*time.Minute {
		t.Fatalf("ttl must be capped at 5m, got %v", ttl)
	}
}

func TestRedisCacheExpiredNotStored(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	cache := NewRedisCache(rdb, nil)

	cache.Set(ctx, "42", "classic", AccessResult{Allowed: false, ExpiresAtUnix: time.Now().Add(-time.Minute).Unix(), Reason: "expired"})
	if mr.Exists("access:42:classic") {
		t.Fatal("expired result must not be stored")
	}
}

func TestRedisCacheKeyExpires(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	cache := NewRedisCache(rdb, nil)

	cache.Set(ctx, "42", "classic", AccessResult{Allowed: true, ExpiresAtUnix: time.Now().Add(2 * time.Minute).Unix(), Reason: "active"})
	mr.FastForward(3 * time.Minute)

	if _, ok := cache.Get(ctx, "42", "classic"); ok {
		t.Fatal("expected cache miss after ttl expiration")
	}
}

func TestRedisCacheInvalidJSON(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()

	mr.Set("access:42:classic", "not-json")
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	cache := NewRedisCache(rdb, nil)

	if _, ok := cache.Get(ctx, "42", "classic"); ok {
		t.Fatal("expected cache miss for invalid json")
	}
}

func TestRedisCacheRedisUnavailable(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	addr := mr.Addr()
	rdb := redis.NewClient(&redis.Options{
		Addr:        addr,
		MaxRetries:  -1,
		DialTimeout: 100 * time.Millisecond,
	})
	defer rdb.Close()
	cache := NewRedisCache(rdb, nil)
	mr.Close()

	if _, ok := cache.Get(ctx, "42", "classic"); ok {
		t.Fatal("expected cache miss when redis is down")
	}
	cache.Set(ctx, "42", "classic", AccessResult{Allowed: true, ExpiresAtUnix: time.Now().Add(time.Minute).Unix(), Reason: "active"})
}
