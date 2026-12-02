package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	monitoring "portMonitoring/monitoring"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTelemetryEndpointReturnsLiveAISPosition(t *testing.T) {
	engine := NewWorkflowEngine(
		Config{
			ArrivalZone:    defaultTestZone(),
			DefaultProfile: testVesselProfile(),
		},
		fakeTelemetryReader{telemetry: testTelemetry()},
		nil,
		nil,
		nil,
	)
	request := httptest.NewRequest(http.MethodGet, "/api/vessels/MSC-042/telemetry", nil)
	response := httptest.NewRecorder()

	engine.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", response.Code, response.Body.String())
	}
	var result struct {
		AssetID      string  `json:"assetId"`
		Latitude     float64 `json:"latitude"`
		Longitude    float64 `json:"longitude"`
		SpeedKnots   float64 `json:"speedKnots"`
		EstimatedETA string  `json:"estimatedETA"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.AssetID != "MSC-042" || result.Latitude != 51.97 ||
		result.Longitude != 3.2 || result.SpeedKnots != 8 || result.EstimatedETA == "" {
		t.Fatalf("unexpected live telemetry response: %+v", result)
	}
}

func TestTelemetryEndpointReturnsNotFoundForUnknownAsset(t *testing.T) {
	engine := NewWorkflowEngine(
		Config{ArrivalZone: defaultTestZone(), DefaultProfile: testVesselProfile()},
		fakeTelemetryReader{err: status.Error(codes.NotFound, "unknown asset")},
		nil,
		nil,
		nil,
	)
	request := httptest.NewRequest(http.MethodGet, "/api/vessels/missing/telemetry", nil)
	response := httptest.NewRecorder()

	engine.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected HTTP 404, got %d", response.Code)
	}
}

func TestConfigEndpointReturnsPortGeometry(t *testing.T) {
	profile := testVesselProfile()
	engine := NewWorkflowEngine(
		Config{
			ArrivalZone:    monitoring.ArrivalZone{Latitude: 60.12345, Longitude: 4.56789, RadiusKM: 7},
			DefaultProfile: profile,
		},
		nil,
		nil,
		nil,
		nil,
	)
	request := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	response := httptest.NewRecorder()

	engine.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d", response.Code)
	}
	body := response.Body.String()
	for _, expected := range []string{
		`"portLatitude":60.12345`,
		`"portLongitude":4.56789`,
		`"zoneRadiusKm":7`,
		`"defaultAssetId":"` + profile.AssetID + `"`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("config response is missing %q: %s", expected, body)
		}
	}
}

func TestWorkflowEventsFlushHeadersBeforeFirstUpdate(t *testing.T) {
	engine := NewWorkflowEngine(Config{}, nil, nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodGet, "/api/events", nil).WithContext(ctx)
	response := httptest.NewRecorder()

	engine.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("expected event stream content type, got %q", response.Header().Get("Content-Type"))
	}
}
