package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"api-gateway/config"
	monitoringv1 "portMonitoring/gen/monitoring/v1"
	"portMonitoring/monitoring"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestHTTPRoutesPreserveAndRewritePaths(t *testing.T) {
	type observedRequest struct {
		path   string
		query  string
		method string
		body   string
	}
	requests := make(chan observedRequest, 2)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read upstream body: %v", err)
			return
		}
		requests <- observedRequest{
			path:   r.URL.Path,
			query:  r.URL.RawQuery,
			method: r.Method,
			body:   string(body),
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, "upstream response")
	}))
	defer backend.Close()

	gateway, err := NewRouter(testConfig(
		config.Route{Prefix: "/api", Upstream: backend.URL, Protocol: config.ProtocolREST},
		config.Route{
			Prefix:       "/soap/ws",
			Upstream:     backend.URL,
			UpstreamPath: "/ws",
			StripPrefix:  true,
			Protocol:     config.ProtocolSOAP,
		},
	))
	if err != nil {
		t.Fatal(err)
	}
	defer gateway.Close()

	healthResponse := httptest.NewRecorder()
	gateway.ServeHTTP(healthResponse, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if healthResponse.Code != http.StatusOK || strings.TrimSpace(healthResponse.Body.String()) != "ok" {
		t.Fatalf("unexpected health response: %d %q", healthResponse.Code, healthResponse.Body.String())
	}

	for _, test := range []struct {
		path, wantPath, query string
		method                string
		body                  string
	}{
		{path: "/api/vessels?status=arriving", wantPath: "/api/vessels", query: "status=arriving", method: http.MethodGet},
		{path: "/soap/ws/douane.wsdl", wantPath: "/ws/douane.wsdl", method: http.MethodPost, body: "<soap/>"},
	} {
		request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
		response := httptest.NewRecorder()
		gateway.ServeHTTP(response, request)
		if response.Code != http.StatusAccepted || response.Body.String() != "upstream response" {
			t.Fatalf("unexpected gateway response for %s: %d %q", test.path, response.Code, response.Body.String())
		}
		got := <-requests
		if got.path != test.wantPath || got.query != test.query || got.method != test.method || got.body != test.body {
			t.Fatalf("unexpected upstream request for %s: %+v", test.path, got)
		}
	}
}

func TestGatewayProxiesStreamingGRPCOnTheSameListener(t *testing.T) {
	upstreamListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	upstream := grpc.NewServer()
	monitoringv1.RegisterPortMonitoringServer(upstream, monitoring.NewService())
	go func() {
		_ = upstream.Serve(upstreamListener)
	}()
	defer upstream.Stop()

	gatewayConfig := testConfig()
	gatewayConfig.GRPC.Upstream = upstreamListener.Addr().String()
	gateway, err := NewRouter(gatewayConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer gateway.Close()

	gatewayListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	httpServer := &http.Server{Handler: gateway}
	go func() {
		_ = httpServer.Serve(gatewayListener)
	}()
	defer httpServer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	connection, err := grpc.NewClient(
		gatewayListener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()

	client := monitoringv1.NewPortMonitoringClient(connection)
	alerts, err := client.SubscribeAlerts(ctx, &monitoringv1.SubscribeAlertsRequest{AssetId: "MSC-042"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := alerts.Header(); err != nil {
		t.Fatal(err)
	}

	stream, err := client.StreamTelemetry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	moving := &monitoringv1.Telemetry{
		AssetId:    "MSC-042",
		AssetType:  monitoringv1.AssetType_ASSET_TYPE_VESSEL,
		ObservedAt: timestamppb.Now(),
		SpeedKnots: 7,
	}
	stopped := &monitoringv1.Telemetry{
		AssetId:    "MSC-042",
		AssetType:  monitoringv1.AssetType_ASSET_TYPE_VESSEL,
		ObservedAt: timestamppb.New(moving.ObservedAt.AsTime().Add(time.Second)),
	}
	if err := stream.Send(moving); err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(stopped); err != nil {
		t.Fatal(err)
	}
	summary, err := stream.CloseAndRecv()
	if err != nil {
		t.Fatal(err)
	}
	if summary.AcceptedCount != 2 || summary.AlertCount != 1 {
		t.Fatalf("unexpected proxied telemetry summary: %+v", summary)
	}

	alert, err := alerts.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if alert.Code != "VESSEL_STOPPED_UNEXPECTEDLY" {
		t.Fatalf("unexpected proxied alert: %+v", alert)
	}

	latest, err := client.GetLatestTelemetry(ctx, &monitoringv1.GetLatestTelemetryRequest{AssetId: "MSC-042"})
	if err != nil {
		t.Fatal(err)
	}
	if latest.SpeedKnots != 0 {
		t.Fatalf("unexpected proxied latest reading: %+v", latest)
	}
}

func testConfig(routes ...config.Route) *config.Config {
	return &config.Config{
		Server: config.ServerConfig{
			ListenAddr:        ":0",
			ReadHeaderTimeout: time.Second,
		},
		Routes: routes,
		GRPC:   config.GRPCConfig{Upstream: "127.0.0.1:9004"},
	}
}
