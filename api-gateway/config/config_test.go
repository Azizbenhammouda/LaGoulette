package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadProjectConfig(t *testing.T) {
	cfg, err := Load("../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.ListenAddr != ":8080" || cfg.GRPC.Upstream != "localhost:9004" {
		t.Fatalf("unexpected gateway configuration: %+v", cfg)
	}
	if len(cfg.Routes) != 3 {
		t.Fatalf("expected REST, GraphQL, and SOAP routes, got %d", len(cfg.Routes))
	}
}

func TestValidateRejectsInvalidRouteAndAcceptsOmittedTimeout(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{ListenAddr: ":8080", ReadHeaderTimeout: time.Second},
		GRPC:   GRPCConfig{Upstream: "localhost:9004"},
		Routes: []Route{{
			Prefix:   "/graphql",
			Upstream: "http://localhost:9002",
			Protocol: ProtocolGraphQL,
		}},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("zero optional response timeout should be valid: %v", err)
	}

	cfg.Routes[0].Protocol = "grpc"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "unsupported HTTP protocol") {
		t.Fatalf("expected gRPC-over-HTTP route to be rejected, got %v", err)
	}
}
