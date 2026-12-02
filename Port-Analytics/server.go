package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"portAnalytics/graph"
	"portAnalytics/upstream"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/lru"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/vektah/gqlparser/v2/ast"
)

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	port := envOrDefault("PORT", "9002")
	retention, err := time.ParseDuration(envOrDefault("ALERT_RETENTION", "30m"))
	if err != nil || retention <= 0 {
		log.Fatal("ALERT_RETENTION must be a positive duration")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Port-Analytics stores nothing: every field is read from the owning service.
	alerts := upstream.NewAlertFeed(retention)
	go alerts.Run(ctx, envOrDefault("MONITORING_GRPC_ADDR", "localhost:9004"))
	resolver := graph.NewResolver(graph.Sources{
		Port:      upstream.NewPortManagement(envOrDefault("PORT_MANAGEMENT_URL", "http://localhost:9001")),
		Workflows: upstream.NewOrchestrator(envOrDefault("ORCHESTRATOR_URL", "http://localhost:9005")),
		Customs:   upstream.NewDouane(envOrDefault("DOUANE_SOAP_URL", "http://localhost:9003/ws")),
		Alerts:    alerts,
	})

	srv := handler.New(graph.NewExecutableSchema(graph.Config{Resolvers: resolver}))
	srv.AddTransport(transport.Options{})
	srv.AddTransport(transport.GET{})
	srv.AddTransport(transport.POST{})
	srv.SetQueryCache(lru.New[*ast.QueryDocument](1000))
	srv.Use(extension.Introspection{})
	srv.Use(extension.AutomaticPersistedQuery{Cache: lru.New[string](100)})
	// One upstream snapshot per GraphQL operation.
	srv.AroundOperations(func(ctx context.Context, next graphql.OperationHandler) graphql.ResponseHandler {
		return next(resolver.WithSnapshot(ctx))
	})

	mux := http.NewServeMux()
	// Behind the API gateway the query endpoint is /graphql/query, so the playground
	// must be told where to send requests.
	mux.Handle("/", playground.Handler("GraphQL playground", envOrDefault("PLAYGROUND_QUERY_ENDPOINT", "/query")))
	mux.Handle("/query", srv)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})

	server := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("GraphQL aggregation service on http://localhost:%s/ (playground)", port)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
