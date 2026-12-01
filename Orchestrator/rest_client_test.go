package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRESTClientAllocatesDemoBerthAndSchedulesContainers(t *testing.T) {
	vessel := PortVessel{ID: "vessel-id", IMO: "1234567", Name: "MSC-042"}
	berth := PortBerth{ID: "berth-id", Name: "Berth-A1", Terminal: "Container Terminal"}
	containers := []PortContainer{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/api/vessels":
			http.Error(w, "already exists", http.StatusConflict)
		case req.Method == http.MethodGet && req.URL.Path == "/api/vessels":
			_ = json.NewEncoder(w).Encode([]PortVessel{vessel})
		case req.Method == http.MethodGet && req.URL.Path == "/api/berths/available":
			available := []PortBerth{}
			if berth.Status == "available" {
				available = append(available, berth)
			}
			_ = json.NewEncoder(w).Encode(available)
		case req.Method == http.MethodPost && req.URL.Path == "/api/berths":
			berth.Status = "available"
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(berth)
		case req.Method == http.MethodPost && req.URL.Path == "/api/berth-reservations":
			berth.Status = "occupied"
			_ = json.NewEncoder(w).Encode(berth)
		case req.Method == http.MethodGet && req.URL.Path == "/api/containers":
			if req.URL.Query().Get("vessel_id") != vessel.ID {
				t.Errorf("unexpected vessel filter: %s", req.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode(containers)
		case req.Method == http.MethodPost && req.URL.Path == "/api/containers":
			var input struct {
				ContainerNumber string `json:"container_number"`
				VesselID        string `json:"vessel_id"`
				CargoType       string `json:"cargo_type"`
			}
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
				t.Error(err)
				return
			}
			if input.VesselID != vessel.ID || input.CargoType != "GENERAL" {
				t.Errorf("invalid REST container payload: %+v", input)
			}
			container := PortContainer{
				ID:              fmt.Sprintf("container-%d", len(containers)+1),
				ContainerNumber: input.ContainerNumber,
				VesselID:        input.VesselID,
				CargoType:       input.CargoType,
				Status:          "EXPECTED",
			}
			containers = append(containers, container)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(container)
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := NewRESTClient(server.URL)
	ctx := context.Background()
	registered, err := client.RegisterVessel(ctx, testVesselProfile())
	if err != nil || registered.ID != vessel.ID {
		t.Fatalf("failed to find existing REST vessel: vessel=%+v err=%v", registered, err)
	}
	reserved, err := client.AllocateBerth(ctx, Config{
		DemoMode:         true,
		DefaultBerthName: "Berth-A1",
		DefaultTerminal:  "Container Terminal",
	})
	if err != nil || reserved.Status != "occupied" {
		t.Fatalf("failed to reserve berth: berth=%+v err=%v", reserved, err)
	}
	scheduled, err := client.ScheduleContainers(ctx, vessel.ID, []ContainerManifest{
		{ContainerNumber: "SPT123456701", CargoType: "GENERAL"},
	})
	if err != nil || len(scheduled) != 1 || scheduled[0].Status != "EXPECTED" {
		t.Fatalf("failed to schedule container: containers=%+v err=%v", scheduled, err)
	}

}
