package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	config, err := loadConfig()
	if err != nil {
		log.Fatalf("load orchestrator configuration: %v", err)
	}
	database, err := gorm.Open(postgres.Open(config.PostgresConfig), &gorm.Config{})
	if err != nil {
		log.Fatalf("connect to PostgreSQL: %v", err)
	}
	sqlDB, err := database.DB()
	if err != nil {
		log.Fatalf("open PostgreSQL connection pool: %v", err)
	}
	defer func() {
		if err := sqlDB.Close(); err != nil {
			log.Printf("close PostgreSQL connection pool: %v", err)
		}
	}()
	startupContext, startupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := sqlDB.PingContext(startupContext); err != nil {
		startupCancel()
		log.Fatalf("verify PostgreSQL connection: %v", err)
	}
	startupCancel()

	redisOptions := &redis.Options{
		Addr:     config.RedisAddress,
		Password: config.RedisPassword,
	}
	if config.RedisTLSEnabled {
		host, _, err := net.SplitHostPort(config.RedisAddress)
		if err != nil {
			log.Fatalf("invalid REDIS_ADDR: %v", err)
		}
		redisOptions.TLSConfig = &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	}
	redisClient := redis.NewClient(redisOptions)
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("close Redis client: %v", err)
		}
	}()
	startupContext, startupCancel = context.WithTimeout(context.Background(), 10*time.Second)
	if err := redisClient.Ping(startupContext).Err(); err != nil {
		startupCancel()
		log.Fatalf("verify Redis connection: %v", err)
	}
	startupCancel()

	store, err := newPersistentWorkflowStore(database, redisClient, config.RedisCacheTTL, config.AlertDedupTTL)
	if err != nil {
		log.Fatalf("initialize persistent workflow store: %v", err)
	}
	connection, err := grpc.NewClient(
		config.MonitoringAddress,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatalf("create monitoring gRPC client: %v", err)
	}
	defer connection.Close()

	monitoringClient := monitoringv1.NewPortMonitoringClient(connection)
	engine := NewWorkflowEngine(
		config,
		monitoringClient,
		NewSOAPClient(config.SOAPEndpoint),
		NewRESTClient(config.RESTBaseURL),
		NewGraphQLClient(config.GraphQLURL),
		store,
	)
	if err := engine.RegisterProfile(config.DefaultProfile); err != nil {
		log.Fatalf("persist default vessel profile: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	alertReader := newAlertReader(config)
	defer func() {
		if err := alertReader.Close(); err != nil {
			log.Printf("close Kafka alert reader: %v", err)
		}
	}()
	eventWriter := newWorkflowEventWriter(config)
	defer func() {
		if err := eventWriter.Close(); err != nil {
			log.Printf("close Kafka workflow event writer: %v", err)
		}
	}()
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		for {
			err := ensureKafkaTopics(ctx, config)
			if err == nil {
				break
			}
			log.Printf("prepare Kafka topics (retrying): %v", err)
			if !waitForKafkaRetry(ctx, 2*time.Second) {
				return
			}
		}
		engine.ConsumeAlerts(ctx, alertReader, config.KafkaBrokers, config.KafkaTLSEnabled)
	}()
	go func() {
		defer workers.Done()
		engine.PublishWorkflowEvents(ctx, eventWriter)
	}()

	server := &http.Server{
		Addr:              config.ListenAddress,
		Handler:           engine.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("vessel-arrival orchestrator listening on %s", config.ListenAddress)
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("orchestrator HTTP server stopped: %v", err)
		}
		stop()
	}
	shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		log.Printf("shut down orchestrator HTTP server: %v", err)
	}
	workers.Wait()
}
