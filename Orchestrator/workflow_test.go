package main

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	monitoringv1 "portMonitoring/gen/monitoring/v1"
	monitoring "portMonitoring/monitoring"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestHandleArrivalRunsAndDeduplicatesWorkflow(t *testing.T) {
	profile := testVesselProfile()
	steps := []string{}
	analytics := &fakeAnalytics{}
	engine := NewWorkflowEngine(
		Config{
			ArrivalZone:    defaultTestZone(),
			DefaultProfile: profile,
		},
		fakeTelemetryReader{telemetry: testTelemetry()},
		&fakeCustoms{steps: &steps},
		&fakePortWorkflow{steps: &steps},
		analytics,
	)
	alert := testArrivalAlert("alert-1")

	if err := engine.HandleArrival(context.Background(), alert); err != nil {
		t.Fatal(err)
	}
	workflows, err := engine.Workflows()
	if err != nil {
		t.Fatal(err)
	}
	if len(workflows) != 1 {
		t.Fatalf("expected one workflow, got %d", len(workflows))
	}
	workflow := workflows[0]
	if workflow.Status != "COMPLETED" || workflow.ClearanceStatus != "CLEARED" {
		t.Fatalf("workflow did not complete successfully: %+v", workflow)
	}
	if workflow.BerthName != "Berth-A1" || workflow.Terminal != "Container Terminal" ||
		workflow.ContainerCount != 1 || workflow.ETA.IsZero() {
		t.Fatalf("workflow is missing allocated port resources: %+v", workflow)
	}
	if !reflect.DeepEqual(steps, []string{
		"soap.register",
		"soap.submit",
		"soap.verify",
		"soap.clear",
		"rest.vessel",
		"rest.berth",
		"rest.containers",
	}) {
		t.Fatalf("workflow steps ran in the wrong order: %v", steps)
	}
	if analytics.synced == nil || analytics.synced.ImoNumber != profile.IMO ||
		analytics.synced.CustomsClearance != "CLEARED" || analytics.synced.ContainerCount != 1 {
		t.Fatalf("GraphQL did not receive the consolidated vessel: %+v", analytics.synced)
	}

	if err := engine.HandleArrival(context.Background(), alert); err != nil {
		t.Fatal(err)
	}
	workflows, err = engine.Workflows()
	if err != nil {
		t.Fatal(err)
	}
	if len(workflows) != 1 || len(steps) != 7 {
		t.Fatalf("duplicate alert started the workflow again: workflows=%d steps=%v", len(workflows), steps)
	}
}

func TestHandleArrivalRecordsFailedStep(t *testing.T) {
	steps := []string{}
	engine := NewWorkflowEngine(
		Config{ArrivalZone: defaultTestZone(), DefaultProfile: testVesselProfile()},
		fakeTelemetryReader{telemetry: testTelemetry()},
		&fakeCustoms{steps: &steps, failAt: "soap.verify"},
		&fakePortWorkflow{steps: &steps},
		&fakeAnalytics{},
	)

	err := engine.HandleArrival(context.Background(), testArrivalAlert("alert-failed"))
	if err == nil {
		t.Fatal("expected customs verification failure")
	}
	workflows, err := engine.Workflows()
	if err != nil {
		t.Fatal(err)
	}
	if len(workflows) != 1 || workflows[0].Status != "FAILED" ||
		workflows[0].Stage != "Workflow failed" || workflows[0].Error == "" {
		t.Fatalf("failed workflow state was not recorded: %+v", workflows)
	}
	if len(steps) != 3 {
		t.Fatalf("workflow continued after customs verification failed: %v", steps)
	}
}

func TestRegisterProfileValidatesIMOAndContainerTypes(t *testing.T) {
	engine := NewWorkflowEngine(Config{DefaultProfile: testVesselProfile()}, nil, nil, nil, nil)
	profile := testVesselProfile()
	profile.IMO = "1234"
	if err := engine.RegisterProfile(profile); err == nil {
		t.Fatal("expected invalid IMO to be rejected")
	}
	profile = testVesselProfile()
	profile.Containers[0].CargoType = "UNKNOWN"
	if err := engine.RegisterProfile(profile); err == nil {
		t.Fatal("expected unsupported container cargo type to be rejected")
	}
}

func TestEstimateArrivalUsesPortDistanceAndSpeed(t *testing.T) {
	zone := defaultTestZone()
	telemetry := testTelemetry()
	telemetry.Latitude = zone.Latitude + 0.1
	telemetry.SpeedKnots = 10
	eta := estimateArrival(telemetry, zone)
	if !eta.After(time.Now()) || eta.Sub(time.Now()) > time.Hour {
		t.Fatalf("unexpected ETA: %s", eta)
	}
}

type fakeTelemetryReader struct {
	telemetry *monitoringv1.Telemetry
	err       error
}

func (f fakeTelemetryReader) GetLatestTelemetry(
	context.Context,
	*monitoringv1.GetLatestTelemetryRequest,
	...grpc.CallOption,
) (*monitoringv1.Telemetry, error) {
	return f.telemetry, f.err
}

type fakeCustoms struct {
	steps  *[]string
	failAt string
}

func (f *fakeCustoms) appendStep(name string) error {
	*f.steps = append(*f.steps, name)
	if f.failAt == name {
		return errors.New("customs system unavailable")
	}
	return nil
}

func (f *fakeCustoms) RegisterVessel(context.Context, VesselProfile) error {
	return f.appendStep("soap.register")
}
func (f *fakeCustoms) SubmitDeclaration(context.Context, VesselProfile, string) error {
	return f.appendStep("soap.submit")
}
func (f *fakeCustoms) VerifyDeclaration(context.Context, string) error {
	return f.appendStep("soap.verify")
}
func (f *fakeCustoms) ClearCargo(context.Context, string) error {
	return f.appendStep("soap.clear")
}

type fakePortWorkflow struct {
	steps *[]string
}

func (f *fakePortWorkflow) RegisterVessel(context.Context, VesselProfile) (PortVessel, error) {
	*f.steps = append(*f.steps, "rest.vessel")
	return PortVessel{ID: "rest-vessel-id", IMO: "1234567", Name: "MSC-042"}, nil
}
func (f *fakePortWorkflow) AllocateBerth(context.Context, Config) (PortBerth, error) {
	*f.steps = append(*f.steps, "rest.berth")
	return PortBerth{ID: "berth-id", Name: "Berth-A1", Terminal: "Container Terminal", Status: "occupied"}, nil
}
func (f *fakePortWorkflow) ScheduleContainers(
	context.Context,
	string,
	[]ContainerManifest,
) ([]PortContainer, error) {
	*f.steps = append(*f.steps, "rest.containers")
	return []PortContainer{{
		ID: "container-id", ContainerNumber: "SPT123456701", CargoType: "GENERAL", Status: "EXPECTED",
	}}, nil
}

type fakeAnalytics struct {
	synced *DashboardVessel
}

func (f *fakeAnalytics) VerifyVessel(_ context.Context, vessel DashboardVessel) error {
	f.synced = &vessel
	return nil
}
func (f *fakeAnalytics) QueryVessel(context.Context, string) (DashboardVessel, error) {
	if f.synced == nil {
		return DashboardVessel{}, errors.New("not synchronized")
	}
	return *f.synced, nil
}

func testVesselProfile() VesselProfile {
	return VesselProfile{
		AssetID:           "MSC-042",
		IMO:               "1234567",
		Name:              "MSC-042",
		Flag:              "Panama",
		VesselType:        "Container Ship",
		CargoDescription:  "General cargo",
		DocumentReference: "DOC-42",
		Containers:        []ContainerManifest{{ContainerNumber: "SPT123456701", CargoType: "GENERAL"}},
	}
}

func testTelemetry() *monitoringv1.Telemetry {
	return &monitoringv1.Telemetry{
		AssetId:        "MSC-042",
		AssetType:      monitoringv1.AssetType_ASSET_TYPE_VESSEL,
		ObservedAt:     timestamppb.Now(),
		Latitude:       51.97,
		Longitude:      3.2,
		SpeedKnots:     8,
		HeadingDegrees: 180,
	}
}

func testArrivalAlert(id string) *monitoringv1.OperationalAlert {
	return &monitoringv1.OperationalAlert{
		Id:         id,
		AssetId:    "MSC-042",
		AssetType:  monitoringv1.AssetType_ASSET_TYPE_VESSEL,
		Severity:   "INFO",
		Code:       arrivalAlertCode,
		Message:    "Vessel entered the port arrival zone",
		DetectedAt: timestamppb.Now(),
	}
}

func defaultTestZone() monitoring.ArrivalZone {
	return monitoring.ArrivalZone{Latitude: 51.95, Longitude: 3.2, RadiusKM: 5}
}
