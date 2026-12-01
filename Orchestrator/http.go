package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (e *WorkflowEngine) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if !e.Ready() {
			http.Error(w, "waiting for gRPC monitoring subscription", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /api/workflows", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, e.Workflows())
	})
	mux.HandleFunc("GET /api/workflows/{id}", func(w http.ResponseWriter, req *http.Request) {
		workflow, ok := e.Workflow(req.PathValue("id"))
		if !ok {
			http.NotFound(w, req)
			return
		}
		writeJSON(w, http.StatusOK, workflow)
	})
	mux.HandleFunc("GET /api/events", e.eventsHandler)
	mux.HandleFunc("POST /api/vessel-profiles", e.registerProfileHandler)
	mux.HandleFunc("GET /api/graphql/vessels/{id}", e.graphVesselHandler)
	mux.HandleFunc("GET /api/vessels/{assetId}/telemetry", e.telemetryHandler)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page := strings.NewReplacer(
			"{{port_lat}}", strconv.FormatFloat(e.config.ArrivalZone.Latitude, 'f', 5, 64),
			"{{port_lon}}", strconv.FormatFloat(e.config.ArrivalZone.Longitude, 'f', 5, 64),
			"{{zone_radius_km}}", strconv.FormatFloat(e.config.ArrivalZone.RadiusKM, 'f', 1, 64),
			"{{demo_asset_id}}", html.EscapeString(e.config.DefaultProfile.AssetID),
		).Replace(dashboardHTML)
		_, _ = io.WriteString(w, page)
	})
	return mux
}

func (e *WorkflowEngine) registerProfileHandler(w http.ResponseWriter, req *http.Request) {
	req.Body = http.MaxBytesReader(w, req.Body, 1<<20)
	var profile VesselProfile
	decoder := json.NewDecoder(req.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&profile); err != nil {
		http.Error(w, "Invalid vessel profile", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "Request must contain one JSON object", http.StatusBadRequest)
		return
	}
	if err := e.RegisterProfile(profile); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (e *WorkflowEngine) graphVesselHandler(w http.ResponseWriter, req *http.Request) {
	vessel, err := e.analytics.QueryVessel(req.Context(), req.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, vessel)
}

func (e *WorkflowEngine) telemetryHandler(w http.ResponseWriter, req *http.Request) {
	assetID := strings.TrimSpace(req.PathValue("assetId"))
	telemetry, err := e.telemetry.GetLatestTelemetry(
		req.Context(),
		&monitoringv1.GetLatestTelemetryRequest{AssetId: assetID},
	)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			http.NotFound(w, req)
			return
		}
		http.Error(w, "Monitoring service is unavailable", http.StatusBadGateway)
		return
	}
	if telemetry == nil || telemetry.ObservedAt == nil || telemetry.ObservedAt.CheckValid() != nil {
		http.Error(w, "Monitoring service returned invalid telemetry", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"assetId":      telemetry.AssetId,
		"assetType":    telemetry.AssetType.String(),
		"latitude":     telemetry.Latitude,
		"longitude":    telemetry.Longitude,
		"speedKnots":   telemetry.SpeedKnots,
		"heading":      telemetry.HeadingDegrees,
		"activity":     telemetry.Activity,
		"observedAt":   telemetry.ObservedAt.AsTime(),
		"estimatedETA": estimateArrival(telemetry, e.config.ArrivalZone),
	})
}

func (e *WorkflowEngine) eventsHandler(w http.ResponseWriter, req *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming is not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	subscriptionID, events := e.Subscribe()
	defer e.Unsubscribe(subscriptionID)
	for {
		select {
		case <-req.Context().Done():
			return
		case workflow := <-events:
			payload, err := json.Marshal(workflow)
			if err != nil {
				log.Printf("encode workflow event: %v", err)
				continue
			}
			if _, err := fmt.Fprintf(w, "event: workflow\ndata: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func (e *WorkflowEngine) ListenForArrivals(ctx context.Context, client monitoringv1.PortMonitoringClient) {
	backoff := time.Second
	for ctx.Err() == nil {
		stream, err := client.SubscribeAlerts(ctx, &monitoringv1.SubscribeAlertsRequest{})
		if err == nil {
			_, err = stream.Header()
		}
		if err != nil {
			e.ready.Store(false)
			if ctx.Err() == nil {
				log.Printf("subscribe to vessel-arrival events: %v", err)
			}
			if !waitForRetry(ctx, backoff) {
				return
			}
			if backoff < 10*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		e.ready.Store(true)
		log.Printf("subscribed to gRPC vessel-arrival events")
		for {
			alert, err := stream.Recv()
			if err != nil {
				e.ready.Store(false)
				if ctx.Err() == nil {
					log.Printf("vessel-arrival event stream ended: %v", err)
				}
				break
			}
			if alert.Code != arrivalAlertCode {
				continue
			}
			go func(event *monitoringv1.OperationalAlert) {
				if err := e.HandleArrival(ctx, event); err != nil {
					log.Printf("vessel-arrival workflow for %s failed: %v", event.AssetId, err)
				}
			}(alert)
		}
		if !waitForRetry(ctx, backoff) {
			return
		}
		if backoff < 10*time.Second {
			backoff *= 2
		}
	}
}

func waitForRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
