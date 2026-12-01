package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGraphQLClientPublishesAndReadsConsolidatedVessel(t *testing.T) {
	var synchronized DashboardVessel
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Error(err)
			return
		}
		switch req.URL.Path {
		case "/internal/workflows/vessel":
			if err := json.Unmarshal(body, &synchronized); err != nil {
				t.Error(err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/query":
			var request struct {
				Variables map[string]string `json:"variables"`
			}
			if err := json.Unmarshal(body, &request); err != nil {
				t.Error(err)
				return
			}
			if request.Variables["id"] != synchronized.ID {
				t.Errorf("query requested unexpected vessel ID: %v", request.Variables)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"vessel": map[string]any{
						"id":               synchronized.ID,
						"name":             synchronized.Name,
						"imoNumber":        synchronized.ImoNumber,
						"status":           synchronized.Status,
						"containerCount":   len(synchronized.Containers),
						"customsClearance": "CLEARED",
						"berth":            synchronized.Berth,
					},
				},
			})
		default:
			http.NotFound(w, req)
		}
	}))
	defer server.Close()

	client := NewGraphQLClient(server.URL+"/query", server.URL+"/internal/workflows/vessel")
	vessel := DashboardVessel{
		ID:               "rest-vessel-id",
		Name:             "MSC-042",
		ImoNumber:        "1234567",
		Status:           "ARRIVING",
		CustomsClearance: "CLEARED",
		Containers:       []DashboardContainer{{ID: "container-1"}},
		Berth:            &DashboardBerth{ID: "berth-1", Name: "Berth-A1", Terminal: "Container Terminal"},
	}
	if err := client.SyncVessel(context.Background(), vessel); err != nil {
		t.Fatal(err)
	}
	if synchronized.ID != vessel.ID || synchronized.ImoNumber != vessel.ImoNumber {
		t.Fatalf("unexpected synchronized GraphQL vessel: %+v", synchronized)
	}
}
