package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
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
			http.Error(w, "waiting for Kafka alert consumer", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /api/workflows", func(w http.ResponseWriter, _ *http.Request) {
		workflows, err := e.Workflows()
		if err != nil {
			http.Error(w, "Failed to retrieve workflows", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, workflows)
	})
	mux.HandleFunc("GET /api/workflows/{id}", func(w http.ResponseWriter, req *http.Request) {
		workflow, ok, err := e.Workflow(req.PathValue("id"))
		if err != nil {
			http.Error(w, "Failed to retrieve workflow", http.StatusInternalServerError)
			return
		}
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
	mux.HandleFunc("GET /api/config", e.configHandler)
	return mux
}

// configHandler exposes the port geometry the frontend needs to draw the arrival zone.
func (e *WorkflowEngine) configHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"portLatitude":   e.config.ArrivalZone.Latitude,
		"portLongitude":  e.config.ArrivalZone.Longitude,
		"zoneRadiusKm":   e.config.ArrivalZone.RadiusKM,
		"defaultAssetId": e.config.DefaultProfile.AssetID,
	})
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
		var persistenceErr *profilePersistenceError
		if errors.As(err, &persistenceErr) {
			http.Error(w, "Failed to persist vessel profile", http.StatusInternalServerError)
			return
		}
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
	flusher.Flush()
	subscriptionID, events := e.Subscribe()
	defer e.Unsubscribe(subscriptionID)
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-req.Context().Done():
			return
		case <-heartbeat.C:
			// Comment lines keep idle proxies from closing the stream.
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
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
