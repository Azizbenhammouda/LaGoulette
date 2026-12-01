package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	config, err := loadConfig()
	if err != nil {
		log.Fatalf("load orchestrator configuration: %v", err)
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
		NewGraphQLClient(config.GraphQLURL, config.GraphQLSyncURL),
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go engine.ListenForArrivals(ctx, monitoringClient)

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
}
