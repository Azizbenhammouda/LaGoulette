package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadProjectConfig(t *testing.T) {
	t.Setenv("GATEWAY_LISTEN_ADDR", "")
	t.Setenv("REST_UPSTREAM", "")
	t.Setenv("GRAPHQL_UPSTREAM", "")
	t.Setenv("SOAP_UPSTREAM", "")
	t.Setenv("GRPC_UPSTREAM", "")
	t.Setenv("WORKFLOW_UPSTREAM", "")
	cfg, err := Load("../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.ListenAddr != ":8080" || cfg.GRPC.Upstream != "localhost:9004" {
		t.Fatalf("unexpected gateway configuration: %+v", cfg)
	}
	if len(cfg.Routes) != 4 {
		t.Fatalf("expected REST, GraphQL, SOAP, and workflow routes, got %d", len(cfg.Routes))
	}
}

func TestLoadAppliesBackendEnvironmentOverrides(t *testing.T) {
	t.Setenv("REST_UPSTREAM", "http://rest.internal:9001")
	t.Setenv("GRPC_UPSTREAM", "monitoring.internal:9004")
	t.Setenv("WORKFLOW_UPSTREAM", "http://workflow.internal:9005")
	cfg, err := Load("../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Routes[0].Upstream != "http://rest.internal:9001" {
		t.Fatalf("REST upstream override not applied: %s", cfg.Routes[0].Upstream)
	}
	if cfg.GRPC.Upstream != "monitoring.internal:9004" {
		t.Fatalf("gRPC upstream override not applied: %s", cfg.GRPC.Upstream)
	}
	if cfg.Routes[3].Upstream != "http://workflow.internal:9005" {
		t.Fatalf("workflow upstream override not applied: %s", cfg.Routes[3].Upstream)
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
