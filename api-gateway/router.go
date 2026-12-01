package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"api-gateway/config"
	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

type Gateway struct {
	handler    http.Handler
	grpcServer *grpc.Server
	grpcConn   *grpc.ClientConn
	transports []*http.Transport
	closeOnce  sync.Once
	closeErr   error
}

func NewRouter(cfg *config.Config) (*Gateway, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthHandler)
	gateway := &Gateway{}

	for _, route := range cfg.Routes {
		proxy, transport, err := NewProxy(route)
		if err != nil {
			gateway.Close()
			return nil, err
		}
		gateway.transports = append(gateway.transports, transport)

		mux.Handle(route.Prefix, proxy)
		mux.Handle(route.Prefix+"/", proxy)
	}

	connection, err := grpc.NewClient(
		cfg.GRPC.Upstream,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		gateway.Close()
		return nil, err
	}
	gateway.grpcConn = connection
	gateway.grpcServer = grpc.NewServer()
	monitoringv1.RegisterPortMonitoringServer(gateway.grpcServer, &monitoringProxy{
		client: monitoringv1.NewPortMonitoringClient(connection),
	})

	gateway.handler = h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor == 2 && strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/grpc") {
			gateway.grpcServer.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	}), &http2.Server{})
	return gateway, nil
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.handler.ServeHTTP(w, r)
}

func (g *Gateway) Close() error {
	g.closeOnce.Do(func() {
		if g.grpcServer != nil {
			g.grpcServer.Stop()
		}
		if g.grpcConn != nil {
			g.closeErr = g.grpcConn.Close()
		}
		for _, transport := range g.transports {
			transport.CloseIdleConnections()
		}
	})
	return g.closeErr
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok\n")
}

func NewProxy(route config.Route) (*httputil.ReverseProxy, *http.Transport, error) {
	target, err := url.Parse(route.Upstream)
	if err != nil {
		return nil, nil, err
	}
	timeout := route.ResponseHeaderTimeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		IdleConnTimeout:       90 * time.Second,
	}
	prefix := route.Prefix
	proxy := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(target)
			incomingPath := request.In.URL.Path
			basePath := target.Path
			if route.StripPrefix {
				incomingPath = strings.TrimPrefix(incomingPath, prefix)
				if incomingPath == "" {
					incomingPath = "/"
				}
			}
			if route.UpstreamPath != "" {
				basePath = route.UpstreamPath
			}
			if incomingPath == "/" && route.StripPrefix && route.UpstreamPath != "" {
				request.Out.URL.Path = basePath
			} else {
				request.Out.URL.Path = singleJoiningSlash(basePath, incomingPath)
			}
			request.Out.URL.RawPath = ""
			request.Out.Host = target.Host
			request.SetXForwarded()
		},
	}
	return proxy, transport, nil
}

func singleJoiningSlash(base, path string) string {
	if base == "" {
		if path == "" {
			return "/"
		}
		if strings.HasPrefix(path, "/") {
			return path
		}
		return "/" + path
	}
	if path == "" || path == "/" {
		return base
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
}

type monitoringProxy struct {
	monitoringv1.UnimplementedPortMonitoringServer
	client monitoringv1.PortMonitoringClient
}

func (p *monitoringProxy) StreamTelemetry(stream monitoringv1.PortMonitoring_StreamTelemetryServer) error {
	upstream, err := p.client.StreamTelemetry(outgoingContext(stream.Context()))
	if err != nil {
		return err
	}
	for {
		telemetry, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			summary, err := upstream.CloseAndRecv()
			if err != nil {
				return err
			}
			return stream.SendAndClose(summary)
		}
		if err != nil {
			return err
		}
		if err := upstream.Send(telemetry); err != nil {
			return err
		}
	}
}

func (p *monitoringProxy) SubscribeAlerts(
	request *monitoringv1.SubscribeAlertsRequest,
	stream monitoringv1.PortMonitoring_SubscribeAlertsServer,
) error {
	upstream, err := p.client.SubscribeAlerts(outgoingContext(stream.Context()), request)
	if err != nil {
		return err
	}
	header, err := upstream.Header()
	if err != nil {
		return err
	}
	if len(header) > 0 {
		if err := stream.SendHeader(header); err != nil {
			return err
		}
	}
	for {
		alert, err := upstream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := stream.Send(alert); err != nil {
			return err
		}
	}
}

func (p *monitoringProxy) GetLatestTelemetry(
	ctx context.Context,
	request *monitoringv1.GetLatestTelemetryRequest,
) (*monitoringv1.Telemetry, error) {
	return p.client.GetLatestTelemetry(outgoingContext(ctx), request)
}

func outgoingContext(ctx context.Context) context.Context {
	incoming, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ctx
	}
	outgoing := metadata.MD{}
	for key, values := range incoming {
		if strings.HasPrefix(key, "grpc-") || strings.HasPrefix(key, ":") ||
			key == "content-type" || key == "te" {
			continue
		}
		outgoing[key] = append([]string(nil), values...)
	}
	return metadata.NewOutgoingContext(ctx, outgoing)
}
