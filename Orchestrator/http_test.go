package main

import (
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

func TestDashboardEmbedsConfiguredPortAndVessel(t *testing.T) {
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
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	engine.Handler().ServeHTTP(response, request)

	page := response.Body.String()
	for _, expected := range []string{
		"aria-label=\"Schematic live vessel approach map\"",
		"Number(\"60.12345\")",
		"Number(\"4.56789\")",
		"port arrival zone 7.0 km",
		profile.AssetID,
	} {
		if !strings.Contains(page, expected) {
			t.Errorf("dashboard is missing %q", expected)
		}
	}
	if strings.Contains(page, "{{") {
		t.Fatal("dashboard contains an unexpanded template placeholder")
	}
}
