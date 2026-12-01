package graph_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"portAnalytics/graph"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
)

func executeQuery(t *testing.T, query string) json.RawMessage {
	t.Helper()

	requestBody, err := json.Marshal(map[string]string{"query": query})
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/query", bytes.NewReader(requestBody))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server := handler.New(graph.NewExecutableSchema(graph.Config{Resolvers: graph.NewResolver()}))
	server.AddTransport(transport.POST{})
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("GraphQL request returned status %d: %s", response.Code, response.Body.String())
	}

	var result struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("GraphQL query returned errors: %v", result.Errors)
	}
	return result.Data
}

func TestVesselProfileConsolidatesPortOperations(t *testing.T) {
	data := executeQuery(t, `{
		vessel(id: "123") {
			id
			eta
			berth { name terminal status }
			containerCount
			customsClearance
			containers { id }
			trucks { id }
			alerts { message severity status }
		}
	}`)

	var result struct {
		Vessel struct {
			ID               string                                  `json:"id"`
			Eta              string                                  `json:"eta"`
			Berth            struct{ Name, Terminal, Status string } `json:"berth"`
			ContainerCount   int                                     `json:"containerCount"`
			CustomsClearance string                                  `json:"customsClearance"`
			Containers       []struct {
				ID string `json:"id"`
			} `json:"containers"`
			Trucks []struct {
				ID string `json:"id"`
			} `json:"trucks"`
			Alerts []struct {
				Message  string `json:"message"`
				Severity string `json:"severity"`
				Status   string `json:"status"`
			} `json:"alerts"`
		} `json:"vessel"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	vessel := result.Vessel
	if vessel.ID != "123" || vessel.Eta == "" || vessel.Berth.Name == "" {
		t.Fatalf("vessel profile is incomplete: %+v", vessel)
	}
	if vessel.ContainerCount != 2 || len(vessel.Containers) != 2 || vessel.CustomsClearance != "PARTIAL" {
		t.Fatalf("unexpected container/customs summary: %+v", vessel)
	}
	if len(vessel.Trucks) != 1 || len(vessel.Alerts) != 1 || vessel.Alerts[0].Status != "ACTIVE" {
		t.Fatalf("expected assigned truck and current alert, got %+v", vessel)
	}
}

func TestAnalyticsAndEmptyVesselProfile(t *testing.T) {
	data := executeQuery(t, `{
		analytics {
			vesselCount arrivingVessels dockedVessels departedVessels containerCount
			terminalCongestion { terminal occupiedBerths totalBerths occupancyRate }
			containerProcessing { status count }
		}
		emptyVessel: vessel(id: "125") {
			containerCount customsClearance
			containers { id }
			trucks { id }
			alerts { id }
		}
	}`)

	var result struct {
		Analytics struct {
			VesselCount     int `json:"vesselCount"`
			ArrivingVessels int `json:"arrivingVessels"`
			DockedVessels   int `json:"dockedVessels"`
			DepartedVessels int `json:"departedVessels"`
			ContainerCount  int `json:"containerCount"`
			Terminals       []struct {
				Occupied int     `json:"occupiedBerths"`
				Total    int     `json:"totalBerths"`
				Rate     float64 `json:"occupancyRate"`
			} `json:"terminalCongestion"`
			ContainerProcessing []struct {
				Status string `json:"status"`
				Count  int    `json:"count"`
			} `json:"containerProcessing"`
		} `json:"analytics"`
		EmptyVessel struct {
			ContainerCount   int    `json:"containerCount"`
			CustomsClearance string `json:"customsClearance"`
			Containers       []struct {
				ID string `json:"id"`
			} `json:"containers"`
			Trucks []struct {
				ID string `json:"id"`
			} `json:"trucks"`
			Alerts []struct {
				ID string `json:"id"`
			} `json:"alerts"`
		} `json:"emptyVessel"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	analytics := result.Analytics
	if analytics.VesselCount != 3 || analytics.ArrivingVessels != 1 || analytics.DockedVessels != 1 ||
		analytics.DepartedVessels != 1 || analytics.ContainerCount != 3 {
		t.Fatalf("unexpected port analytics: %+v", analytics)
	}
	if len(analytics.Terminals) != 2 || analytics.Terminals[0].Total != 1 {
		t.Fatalf("unexpected terminal congestion: %+v", analytics.Terminals)
	}
	processedContainers := 0
	for _, status := range analytics.ContainerProcessing {
		processedContainers += status.Count
	}
	if processedContainers != analytics.ContainerCount {
		t.Fatalf("container processing totals %d but port has %d containers", processedContainers, analytics.ContainerCount)
	}
	empty := result.EmptyVessel
	if empty.ContainerCount != 0 || empty.CustomsClearance != "NONE" ||
		empty.Containers == nil || empty.Trucks == nil || empty.Alerts == nil {
		t.Fatalf("empty vessel should return zero counts and empty lists: %+v", empty)
	}
}
