package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"libkey/internal/library"
	"libkey/internal/platform"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	httpAddr := platform.Env("HTTP_ADDR", ":8080")
	pgDSN := platform.Env("PG_DSN", "postgres://libkey:libkey@postgres-library:5432/library?sslmode=disable")
	subAddr := platform.Env("SUBSCRIPTION_ADDR", "subscription-service:50051")
	kafkaBroker := platform.Env("KAFKA_BROKER", "kafka:9092")
	swaggerPath := platform.Env("SWAGGER_PATH", "/app/docs/swagger.json")

	ctx := context.Background()

	pool, err := connectPostgres(ctx, pgDSN, log)
	if err != nil {
		log.Error("postgres connect failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	repo := library.NewRepo(pool)
	if err := repo.InitSchema(ctx); err != nil {
		log.Error("init schema failed", "err", err)
		os.Exit(1)
	}

	conn, err := grpc.NewClient(subAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("grpc client failed", "err", err)
		os.Exit(1)
	}
	defer conn.Close()

	subClient := library.NewGRPCSubscriptionClient(conn)
	publisher := library.NewKafkaPublisher(kafkaBroker, log)
	defer publisher.Close()

	svc := library.NewService(repo, subClient, publisher, log)
	handler := library.NewHandler(svc, swaggerPath, log)

	log.Info("library-service starting", "addr", httpAddr)
	if err := http.ListenAndServe(httpAddr, handler.Router()); err != nil {
		log.Error("http server failed", "err", err)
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
