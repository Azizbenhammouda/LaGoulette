package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func graphQLServer(t *testing.T, vessel map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/query" {
			http.NotFound(w, req)
			return
		}
		body, _ := io.ReadAll(req.Body)
		var request struct {
			Variables map[string]string `json:"variables"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			t.Error(err)
			return
		}
		if request.Variables["id"] != "rest-vessel-id" {
			t.Errorf("query requested unexpected vessel ID: %v", request.Variables)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"vessel": vessel}})
	}))
}

func expectedVessel() DashboardVessel {
	return DashboardVessel{
		ID:               "rest-vessel-id",
		Name:             "MSC-042",
		ImoNumber:        "1234567",
		CustomsClearance: "CLEARED",
		Containers:       []DashboardContainer{{ID: "container-1"}},
		Berth:            &DashboardBerth{ID: "berth-1", Name: "Berth-A1", Terminal: "Container Terminal"},
	}
}

func TestGraphQLClientVerifiesAggregatedVessel(t *testing.T) {
	server := graphQLServer(t, map[string]any{
		"id": "rest-vessel-id", "name": "MSC-042", "imoNumber": "1234567", "status": "ARRIVING",
		"containerCount": 1, "customsClearance": "CLEARED",
		"berth": map[string]any{"id": "berth-1", "name": "Berth-A1", "terminal": "Container Terminal", "status": "occupied"},
	})
	defer server.Close()

	if err := NewGraphQLClient(server.URL+"/query").VerifyVessel(context.Background(), expectedVessel()); err != nil {
		t.Fatal(err)
	}
}

func TestGraphQLClientRejectsInconsistentVessel(t *testing.T) {
	server := graphQLServer(t, map[string]any{
		"id": "rest-vessel-id", "name": "MSC-042", "imoNumber": "1234567", "status": "ARRIVING",
		"containerCount": 0, "customsClearance": "PENDING", "berth": nil,
	})
	defer server.Close()

	err := NewGraphQLClient(server.URL+"/query").VerifyVessel(context.Background(), expectedVessel())
	if err == nil {
		t.Fatal("expected verification to fail")
	}
	for _, fragment := range []string{"berth", "containers", "customs"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("error %q does not mention %s", err, fragment)
		}
	}
}
