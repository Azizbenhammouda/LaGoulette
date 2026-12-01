package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Protocol string

const (
	ProtocolREST     Protocol = "rest"
	ProtocolGraphQL  Protocol = "graphql"
	ProtocolSOAP     Protocol = "soap"
	ProtocolWorkflow Protocol = "workflow"
)

type ServerConfig struct {
	ListenAddr        string        `yaml:"listen_addr"`
	ReadHeaderTimeout time.Duration `yaml:"read_header_timeout"`
	IdleTimeout       time.Duration `yaml:"idle_timeout"`
}

type Route struct {
	Prefix                string        `yaml:"prefix"`
	Upstream              string        `yaml:"upstream"`
	UpstreamPath          string        `yaml:"upstream_path"`
	StripPrefix           bool          `yaml:"strip_prefix"`
	Protocol              Protocol      `yaml:"protocol"`
	ResponseHeaderTimeout time.Duration `yaml:"response_header_timeout"`
}

type GRPCConfig struct {
	Upstream string `yaml:"upstream"`
}

type Config struct {
	Server ServerConfig `yaml:"server"`
	Routes []Route      `yaml:"routes"`
	GRPC   GRPCConfig   `yaml:"grpc"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading file: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing file: %w", err)
	}
	cfg.applyEnvironment()
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	return &cfg, nil
}

func (c *Config) applyEnvironment() {
	if address := os.Getenv("GATEWAY_LISTEN_ADDR"); address != "" {
		c.Server.ListenAddr = address
	}
	if upstream := os.Getenv("GRPC_UPSTREAM"); upstream != "" {
		c.GRPC.Upstream = upstream
	}
	for i := range c.Routes {
		var name string
		switch c.Routes[i].Protocol {
		case ProtocolREST:
			name = "REST_UPSTREAM"
		case ProtocolGraphQL:
			name = "GRAPHQL_UPSTREAM"
		case ProtocolSOAP:
			name = "SOAP_UPSTREAM"
		case ProtocolWorkflow:
			name = "WORKFLOW_UPSTREAM"
		}
		if upstream := os.Getenv(name); upstream != "" {
			c.Routes[i].Upstream = upstream
		}
	}
}

func (c *Config) Validate() error {
	if c.Server.ListenAddr == "" {
		return fmt.Errorf("server listen address is empty")
	}
	if c.Server.ReadHeaderTimeout <= 0 {
		return fmt.Errorf("server read header timeout must be greater than zero")
	}
	if c.Server.IdleTimeout < 0 {
		return fmt.Errorf("server idle timeout cannot be negative")
	}
	if strings.TrimSpace(c.GRPC.Upstream) == "" {
		return fmt.Errorf("grpc upstream is empty")
	}
	host, port, err := net.SplitHostPort(strings.TrimSpace(c.GRPC.Upstream))
	if err != nil || host == "" || port == "" {
		return fmt.Errorf("grpc upstream must be a host:port address")
	}

	prefixes := make(map[string]struct{}, len(c.Routes))
	for i, route := range c.Routes {
		prefix := strings.TrimSuffix(route.Prefix, "/")
		if prefix == "" || !strings.HasPrefix(prefix, "/") || strings.ContainsAny(prefix, "?#") {
			return fmt.Errorf("route[%d]: prefix must be an absolute non-root path", i)
		}
		if prefix == "/healthz" || strings.HasPrefix(prefix, "/healthz/") {
			return fmt.Errorf("route[%d]: prefix conflicts with the health endpoint", i)
		}
		if route.Prefix != prefix {
			return fmt.Errorf("route[%d]: prefix must not end with a slash", i)
		}
		if _, exists := prefixes[prefix]; exists {
			return fmt.Errorf("route[%d]: duplicate prefix %q", i, prefix)
		}
		prefixes[prefix] = struct{}{}

		if _, err := parseHTTPUpstream(route.Upstream); err != nil {
			return fmt.Errorf("route[%d]: %w", i, err)
		}
		if route.UpstreamPath != "" &&
			(!strings.HasPrefix(route.UpstreamPath, "/") || strings.ContainsAny(route.UpstreamPath, "?#")) {
			return fmt.Errorf("route[%d]: upstream_path must be an absolute path without query or fragment", i)
		}
		if route.ResponseHeaderTimeout < 0 {
			return fmt.Errorf("route[%d]: response_header_timeout cannot be negative", i)
		}
		switch route.Protocol {
		case ProtocolREST, ProtocolGraphQL, ProtocolSOAP, ProtocolWorkflow:
		default:
			return fmt.Errorf("route[%d]: unsupported HTTP protocol %q", i, route.Protocol)
		}
	}
	return nil
}

func parseHTTPUpstream(upstream string) (*url.URL, error) {
	target, err := url.Parse(upstream)
	if err != nil {
		return nil, fmt.Errorf("invalid upstream URL: %w", err)
	}
	if (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return nil, fmt.Errorf("upstream must be an absolute http or https URL")
	}
	if target.User != nil || target.RawQuery != "" || target.Fragment != "" {
		return nil, fmt.Errorf("upstream URL cannot contain credentials, query, or fragment")
	}
	return target, nil
}
