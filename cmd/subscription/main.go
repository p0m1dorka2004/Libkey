package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"time"

	accesspb "libkey/internal/pb/access"
	"libkey/internal/platform"
	"libkey/internal/subscription"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	grpcAddr := platform.Env("GRPC_ADDR", ":50051")
	pgDSN := platform.Env("PG_DSN", "postgres://libkey:libkey@postgres-subscriptions:5432/subscriptions?sslmode=disable")
	redisAddr := platform.Env("REDIS_ADDR", "redis:6379")
	kafkaBroker := platform.Env("KAFKA_BROKER", "kafka:9092")

	ctx := context.Background()

	pool, err := connectPostgres(ctx, pgDSN, log)
	if err != nil {
		log.Error("postgres connect failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	repo := subscription.NewRepo(pool)
	if err := repo.InitSchema(ctx); err != nil {
		log.Error("init schema failed", "err", err)
		os.Exit(1)
	}

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer rdb.Close()
	cache := subscription.NewRedisCache(rdb, log)

	svc := subscription.NewService(repo, cache, log)

	consumer := subscription.NewConsumer(kafkaBroker, svc, log)
	defer consumer.Close()
	go consumer.Run(ctx)

	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		log.Error("listen failed", "err", err)
		os.Exit(1)
	}

	grpcServer := grpc.NewServer()
	accesspb.RegisterSubscriptionServiceServer(grpcServer, subscription.NewServer(svc))

	log.Info("subscription-service starting", "grpc_addr", grpcAddr)
	if err := grpcServer.Serve(lis); err != nil {
		log.Error("grpc server failed", "err", err)
		os.Exit(1)
	}
}

func connectPostgres(ctx context.Context, dsn string, log *slog.Logger) (*pgxpool.Pool, error) {
	var err error
	for i := 1; i <= 10; i++ {
		pool, poolErr := pgxpool.New(ctx, dsn)
		if poolErr == nil {
			if pingErr := pool.Ping(ctx); pingErr == nil {
				return pool, nil
			} else {
				err = pingErr
				pool.Close()
			}
		} else {
			err = poolErr
		}
		log.Warn("postgres not ready, retrying", "attempt", i, "err", err)
		time.Sleep(2 * time.Second)
	}
	return nil, err
}
