package graph_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"portAnalytics/graph"

	gql "github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
)

/* ---------- fake upstream services ---------- */

type fakePort struct {
	vessels    []graph.PortVessel
	berths     []graph.PortBerth
	containers []graph.PortContainer
	trucks     []graph.PortTruck
	err        error
	calls      atomic.Int32
}

func (f *fakePort) Vessels(context.Context) ([]graph.PortVessel, error) {
	f.calls.Add(1)
	return f.vessels, f.err
}
func (f *fakePort) Berths(context.Context) ([]graph.PortBerth, error) { return f.berths, f.err }
func (f *fakePort) Containers(context.Context) ([]graph.PortContainer, error) {
	f.calls.Add(1)
	return f.containers, f.err
}
func (f *fakePort) Trucks(context.Context) ([]graph.PortTruck, error) { return f.trucks, f.err }

type fakeWorkflows struct{ records []graph.WorkflowRecord }

func (f fakeWorkflows) Workflows(context.Context) ([]graph.WorkflowRecord, error) {
	return f.records, nil
}

type fakeCustoms struct {
	records map[string]graph.CustomsRecord
	err     error
}

func (f fakeCustoms) VesselCustoms(_ context.Context, imo string) (graph.CustomsRecord, error) {
	return f.records[imo], f.err
}

type fakeAlerts struct{ alerts []graph.MonitoringAlert }

func (f fakeAlerts) RecentAlerts() []graph.MonitoringAlert { return f.alerts }

func timePtr(t time.Time) *time.Time { return &t }

// newSources models a port with one docked vessel (cleared, berth allocated by a
// workflow, two containers, one truck), one vessel expected and one departed.
func newSources() (graph.Sources, *fakePort) {
	arrived := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	port := &fakePort{
		vessels: []graph.PortVessel{
			{ID: "v1", Name: "MSC-042", IMO: "1234567", InPort: true, Arrival: &arrived, Flag: "Panama"},
			{ID: "v2", Name: "Expected", IMO: "7654321", InPort: true},
			{ID: "v3", Name: "Gone", IMO: "1111111", Departure: timePtr(arrived.Add(time.Hour))},
		},
		berths: []graph.PortBerth{
			{ID: "b1", Name: "Berth-A1", Terminal: "Container Terminal", Status: "occupied"},
			{ID: "b2", Name: "Berth-A2", Terminal: "Container Terminal", Status: "available"},
			{ID: "b3", Name: "Berth-B1", Terminal: "Bulk Terminal", Status: "available"},
		},
		containers: []graph.PortContainer{
			{ID: "c1", ContainerNumber: "SPT01", VesselID: "v1", CargoType: "GENERAL", Status: "STORED"},
			{ID: "c2", ContainerNumber: "SPT02", VesselID: "v1", CargoType: "REEFER", Status: "EXPECTED"},
			{ID: "c3", ContainerNumber: "SPT03", VesselID: "v2", CargoType: "BULK", Status: "EXPECTED"},
		},
		trucks: []graph.PortTruck{
			{ID: "t1", ContainerID: "c1", TruckPlate: "TN-1", ScheduledAt: arrived, Status: "SCHEDULED"},
		},
	}
	return graph.Sources{
		Port: port,
		Workflows: fakeWorkflows{records: []graph.WorkflowRecord{
			{AssetID: "MSC-042", VesselID: "v1", IMO: "1234567", Status: "COMPLETED",
				BerthName: "Berth-A1", Terminal: "Container Terminal", UpdatedAt: arrived},
		}},
		Customs: fakeCustoms{records: map[string]graph.CustomsRecord{
			"1234567": {Found: true, HasDeclaration: true, CustomsStatus: "VERIFIED", ClearanceStatus: "CLEARED"},
			"7654321": {Found: true, HasDeclaration: true, CustomsStatus: "SUBMITTED", ClearanceStatus: "PENDING"},
		}},
		Alerts: fakeAlerts{alerts: []graph.MonitoringAlert{
			{ID: "a1", AssetID: "MSC-042", Severity: "INFO", Code: "VESSEL_ARRIVAL_ZONE_ENTERED", Message: "entered", DetectedAt: arrived},
			{ID: "a2", AssetID: "CRANE-03", Severity: "CRITICAL", Code: "CRANE_FAULT", Message: "fault", DetectedAt: arrived},
		}},
	}, port
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func execute(t *testing.T, sources graph.Sources, query string) gqlResponse {
	t.Helper()
	resolver := graph.NewResolver(sources)
	server := handler.New(graph.NewExecutableSchema(graph.Config{Resolvers: resolver}))
	server.AddTransport(transport.POST{})
	server.AroundOperations(func(ctx context.Context, next gql.OperationHandler) gql.ResponseHandler {
		return next(resolver.WithSnapshot(ctx))
	})
	body, _ := json.Marshal(map[string]string{"query": query})
	request := httptest.NewRequest(http.MethodPost, "/query", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("GraphQL request returned status %d: %s", response.Code, response.Body.String())
	}
	var result gqlResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func mustData(t *testing.T, result gqlResponse, out any) {
	t.Helper()
	if len(result.Errors) > 0 {
		t.Fatalf("GraphQL query returned errors: %v", result.Errors)
	}
	if err := json.Unmarshal(result.Data, out); err != nil {
		t.Fatal(err)
	}
}

/* ---------- tests ---------- */

func TestVesselProfileConsolidatesAllServices(t *testing.T) {
	sources, _ := newSources()
	var result struct {
		Vessel struct {
			ID               string                                  `json:"id"`
			Status           string                                  `json:"status"`
			Eta              string                                  `json:"eta"`
			Berth            struct{ Name, Terminal, Status string } `json:"berth"`
			ContainerCount   int                                     `json:"containerCount"`
			CustomsClearance string                                  `json:"customsClearance"`
			Containers       []struct{ CustomsStatus string }        `json:"containers"`
			Trucks           []struct{ TruckPlate string }           `json:"trucks"`
			Alerts           []struct{ Severity, Status string }     `json:"alerts"`
		} `json:"vessel"`
	}
	mustData(t, execute(t, sources, `{ vessel(id: "v1") {
		id status eta berth { name terminal status } containerCount customsClearance
		containers { customsStatus } trucks { truckPlate } alerts { severity status }
	} }`), &result)

	v := result.Vessel
	if v.ID != "v1" || v.Status != "DOCKED" || v.Eta == "" {
		t.Fatalf("unexpected vessel identity/status: %+v", v)
	}
	// Berth link comes from the orchestrator, berth state from REST.
	if v.Berth.Name != "Berth-A1" || v.Berth.Status != "occupied" {
		t.Fatalf("berth not resolved from workflow + REST: %+v", v.Berth)
	}
	// Clearance comes from SOAP and is inherited by the containers.
	if v.CustomsClearance != "CLEARED" || v.ContainerCount != 2 || v.Containers[0].CustomsStatus != "CLEARED" {
		t.Fatalf("unexpected customs/containers: %+v", v)
	}
	if len(v.Trucks) != 1 || v.Trucks[0].TruckPlate != "TN-1" {
		t.Fatalf("truck appointment not linked through containers: %+v", v.Trucks)
	}
	// Only the alert of this vessel's AIS asset, not the crane fault.
	if len(v.Alerts) != 1 || v.Alerts[0].Status != "ACTIVE" {
		t.Fatalf("unexpected vessel alerts: %+v", v.Alerts)
	}
}

func TestAnalyticsComputedFromLiveRESTData(t *testing.T) {
	sources, port := newSources()
	var result struct {
		Analytics struct {
			VesselCount, ArrivingVessels, DockedVessels, DepartedVessels, ContainerCount int
			TerminalCongestion                                                           []struct {
				Terminal       string
				OccupiedBerths int
				TotalBerths    int
				OccupancyRate  float64
			}
			ContainerProcessing []struct {
				Status string
				Count  int
			}
		} `json:"analytics"`
		Vessels []struct{ ID string } `json:"vessels"`
	}
	mustData(t, execute(t, sources, `{
		analytics { vesselCount arrivingVessels dockedVessels departedVessels containerCount
			terminalCongestion { terminal occupiedBerths totalBerths occupancyRate }
			containerProcessing { status count } }
		vessels { id containerCount }
	}`), &result)

	a := result.Analytics
	if a.VesselCount != 3 || a.ArrivingVessels != 1 || a.DockedVessels != 1 || a.DepartedVessels != 1 || a.ContainerCount != 3 {
		t.Fatalf("unexpected counts: %+v", a)
	}
	// Every REST berth counts, not only berths linked to a vessel.
	if len(a.TerminalCongestion) != 2 || a.TerminalCongestion[1].Terminal != "Container Terminal" ||
		a.TerminalCongestion[1].TotalBerths != 2 || a.TerminalCongestion[1].OccupancyRate != 50 {
		t.Fatalf("unexpected terminal congestion: %+v", a.TerminalCongestion)
	}
	if len(a.ContainerProcessing) != 2 || a.ContainerProcessing[0].Status != "EXPECTED" || a.ContainerProcessing[0].Count != 2 {
		t.Fatalf("unexpected container processing: %+v", a.ContainerProcessing)
	}
	// vessels + analytics + per-vessel containerCount share one snapshot:
	// one Vessels call and one Containers call for the whole operation.
	if calls := port.calls.Load(); calls != 2 {
		t.Fatalf("expected each REST collection to be fetched once per query, got %d calls", calls)
	}
}

func TestCustomsOutageDegradesInsteadOfFailing(t *testing.T) {
	sources, _ := newSources()
	sources.Customs = fakeCustoms{err: errors.New("douane down")}
	var result struct {
		Vessels []struct{ CustomsClearance string } `json:"vessels"`
	}
	mustData(t, execute(t, sources, `{ vessels { customsClearance } }`), &result)
	if len(result.Vessels) != 3 || result.Vessels[0].CustomsClearance != "UNAVAILABLE" {
		t.Fatalf("expected UNAVAILABLE clearance, got %+v", result.Vessels)
	}
}

func TestRESTOutageIsReportedAsGraphQLError(t *testing.T) {
	sources, port := newSources()
	port.err = errors.New("connection refused")
	result := execute(t, sources, `{ analytics { vesselCount } }`)
	if len(result.Errors) == 0 {
		t.Fatal("expected a GraphQL error when Port-Management is unreachable")
	}
}

func TestAlertsAreMappedToVessels(t *testing.T) {
	sources, _ := newSources()
	var result struct {
		Alerts []struct {
			ID       string  `json:"id"`
			VesselID *string `json:"vesselId"`
		} `json:"alerts"`
	}
	mustData(t, execute(t, sources, `{ alerts { id vesselId } }`), &result)
	if len(result.Alerts) != 2 {
		t.Fatalf("expected 2 alerts, got %+v", result.Alerts)
	}
	for _, alert := range result.Alerts {
		switch alert.ID {
		case "a1":
			if alert.VesselID == nil || *alert.VesselID != "v1" {
				t.Fatalf("vessel alert not mapped through workflow asset: %+v", alert)
			}
		case "a2":
			if alert.VesselID != nil {
				t.Fatalf("crane alert must not be attached to a vessel: %+v", alert)
			}
		}
	}
}
