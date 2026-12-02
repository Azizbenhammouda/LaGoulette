package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"time"

	monitoringv1 "portMonitoring/gen/monitoring/v1"
	monitoring "portMonitoring/monitoring"

	"github.com/google/uuid"
	"google.golang.org/grpc"
)

type TelemetryReader interface {
	GetLatestTelemetry(
		context.Context,
		*monitoringv1.GetLatestTelemetryRequest,
		...grpc.CallOption,
	) (*monitoringv1.Telemetry, error)
}

type CustomsWorkflow interface {
	RegisterVessel(context.Context, VesselProfile) error
	SubmitDeclaration(context.Context, VesselProfile, string) error
	VerifyDeclaration(context.Context, string) error
	ClearCargo(context.Context, string) error
}

type PortWorkflow interface {
	RegisterVessel(context.Context, VesselProfile) (PortVessel, error)
	AllocateBerth(context.Context, Config) (PortBerth, error)
	ScheduleContainers(context.Context, string, []ContainerManifest) ([]PortContainer, error)
}

type AnalyticsWorkflow interface {
	VerifyVessel(context.Context, DashboardVessel) error
	QueryVessel(context.Context, string) (DashboardVessel, error)
}

type profilePersistenceError struct {
	err error
}

func (e *profilePersistenceError) Error() string {
	return fmt.Sprintf("persist vessel profile: %v", e.err)
}

func (e *profilePersistenceError) Unwrap() error {
	return e.err
}

type WorkflowEngine struct {
	config    Config
	telemetry TelemetryReader
	customs   CustomsWorkflow
	port      PortWorkflow
	analytics AnalyticsWorkflow
	store     *workflowStore
	ready     atomic.Bool
}

func NewWorkflowEngine(
	config Config,
	telemetry TelemetryReader,
	customs CustomsWorkflow,
	port PortWorkflow,
	analytics AnalyticsWorkflow,
	stores ...*workflowStore,
) *WorkflowEngine {
	store := newWorkflowStore()
	if len(stores) > 0 && stores[0] != nil {
		store = stores[0]
	}
	profile := cloneProfile(config.DefaultProfile)
	if _, exists := store.profiles[profile.AssetID]; !exists {
		store.profiles[profile.AssetID] = profile
	}
	return &WorkflowEngine{
		config:    config,
		telemetry: telemetry,
		customs:   customs,
		port:      port,
		analytics: analytics,
		store:     store,
	}
}

func (e *WorkflowEngine) RegisterProfile(profile VesselProfile) error {
	profile.AssetID = strings.TrimSpace(profile.AssetID)
	profile.IMO = strings.TrimSpace(profile.IMO)
	profile.Name = strings.TrimSpace(profile.Name)
	profile.Flag = strings.TrimSpace(profile.Flag)
	profile.VesselType = strings.TrimSpace(profile.VesselType)
	profile.CargoDescription = strings.TrimSpace(profile.CargoDescription)
	profile.DocumentReference = strings.TrimSpace(profile.DocumentReference)
	for index := range profile.Containers {
		profile.Containers[index].ContainerNumber = strings.TrimSpace(profile.Containers[index].ContainerNumber)
		profile.Containers[index].CargoType = strings.ToUpper(strings.TrimSpace(profile.Containers[index].CargoType))
	}
	if err := validateProfile(profile); err != nil {
		return err
	}
	if err := e.store.saveProfile(profile); err != nil {
		return &profilePersistenceError{err: err}
	}
	return nil
}

func (e *WorkflowEngine) Workflows() ([]Workflow, error) {
	return e.store.list()
}

func (e *WorkflowEngine) Workflow(id string) (Workflow, bool, error) {
	return e.store.get(id)
}

func (e *WorkflowEngine) Subscribe() (uint64, <-chan Workflow) {
	return e.store.subscribe()
}

func (e *WorkflowEngine) Unsubscribe(id uint64) {
	e.store.unsubscribe(id)
}

func (e *WorkflowEngine) Ready() bool {
	return e.ready.Load()
}

func (e *WorkflowEngine) HandleArrival(ctx context.Context, alert *monitoringv1.OperationalAlert) error {
	if alert == nil || alert.Code != arrivalAlertCode {
		return nil
	}
	assetID := strings.TrimSpace(alert.AssetId)
	if assetID == "" || strings.TrimSpace(alert.Id) == "" {
		return fmt.Errorf("arrival event must include alert and asset IDs")
	}
	claimed, err := e.store.claimAlert(ctx, alert.Id)
	if err != nil {
		return err
	}
	if !claimed {
		terminal, err := e.store.alertIsTerminal(ctx, alert.Id)
		if err != nil {
			return err
		}
		if terminal {
			return nil
		}
		return fmt.Errorf("alert %s is already claimed but its workflow is not complete", alert.Id)
	}
	workflow, created, err := e.store.start(alert.Id, uuid.NewString(), assetID)
	if err != nil {
		if releaseErr := e.store.releaseAlert(ctx, alert.Id); releaseErr != nil {
			return errors.Join(err, releaseErr)
		}
		return err
	}
	if !created {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	profile, exists, err := e.store.getProfile(ctx, assetID)
	if err != nil {
		return fmt.Errorf("load vessel profile for asset %q: %w", assetID, err)
	}
	if !exists {
		return e.fail(workflow.ID, fmt.Errorf("no vessel profile registered for AIS asset %q", assetID))
	}
	telemetry, err := e.telemetry.GetLatestTelemetry(ctx, &monitoringv1.GetLatestTelemetryRequest{AssetId: assetID})
	if err != nil {
		return e.fail(workflow.ID, fmt.Errorf("read latest vessel telemetry: %w", err))
	}
	if telemetry == nil || telemetry.AssetType != monitoringv1.AssetType_ASSET_TYPE_VESSEL || telemetry.ObservedAt == nil ||
		telemetry.ObservedAt.CheckValid() != nil {
		return e.fail(workflow.ID, fmt.Errorf("arrival event did not include valid vessel telemetry"))
	}
	eta := estimateArrival(telemetry, e.config.ArrivalZone)
	if _, err := e.store.update(workflow.ID, func(current *Workflow) {
		current.IMO = profile.IMO
		current.VesselName = profile.Name
		current.Latitude = telemetry.Latitude
		current.Longitude = telemetry.Longitude
		current.SpeedKnots = telemetry.SpeedKnots
		current.ETA = eta
		current.Stage = "Customs verification"
		current.Events = append(current.Events, WorkflowEvent{
			At:     time.Now().UTC(),
			Stage:  "Vessel detected",
			Status: "COMPLETED",
			Message: fmt.Sprintf("AIS position %.5f, %.5f at %.1f knots; estimated arrival %s",
				telemetry.Latitude, telemetry.Longitude, telemetry.SpeedKnots, eta.Format(time.RFC3339)),
		})
	}); err != nil {
		return fmt.Errorf("persist workflow telemetry: %w", err)
	}

	declarationNumber := "ARR-" + profile.IMO
	if err := e.customs.RegisterVessel(ctx, profile); err != nil {
		return e.fail(workflow.ID, fmt.Errorf("SOAP vessel registration: %w", err))
	}
	if err := e.record(workflow.ID, "Customs verification", "COMPLETED", "Official vessel registration verified"); err != nil {
		return err
	}
	if err := e.customs.SubmitDeclaration(ctx, profile, declarationNumber); err != nil {
		return e.fail(workflow.ID, fmt.Errorf("SOAP cargo declaration: %w", err))
	}
	if err := e.record(workflow.ID, "Customs verification", "COMPLETED", "Cargo declaration and documents submitted"); err != nil {
		return err
	}
	if err := e.customs.VerifyDeclaration(ctx, declarationNumber); err != nil {
		return e.fail(workflow.ID, fmt.Errorf("SOAP declaration verification: %w", err))
	}
	if _, err := e.store.update(workflow.ID, func(current *Workflow) {
		current.CustomsStatus = "VERIFIED"
		current.Stage = "Cargo clearance"
		current.Events = append(current.Events, WorkflowEvent{
			At: time.Now().UTC(), Stage: "Customs verification", Status: "COMPLETED",
			Message: "Customs declaration and required documents verified",
		})
	}); err != nil {
		return fmt.Errorf("persist customs verification: %w", err)
	}
	if err := e.customs.ClearCargo(ctx, declarationNumber); err != nil {
		return e.fail(workflow.ID, fmt.Errorf("SOAP cargo clearance: %w", err))
	}
	if _, err := e.store.update(workflow.ID, func(current *Workflow) {
		current.CustomsStatus = "CLEARED"
		current.ClearanceStatus = "CLEARED"
		current.Stage = "Port resource allocation"
		current.Events = append(current.Events, WorkflowEvent{
			At: time.Now().UTC(), Stage: "Cargo clearance", Status: "COMPLETED",
			Message: "Cargo clearance validated by customs",
		})
	}); err != nil {
		return fmt.Errorf("persist cargo clearance: %w", err)
	}

	vessel, err := e.port.RegisterVessel(ctx, profile)
	if err != nil {
		return e.fail(workflow.ID, fmt.Errorf("REST vessel registration: %w", err))
	}
	berth, err := e.port.AllocateBerth(ctx, e.config)
	if err != nil {
		return e.fail(workflow.ID, fmt.Errorf("REST berth allocation: %w", err))
	}
	containers, err := e.port.ScheduleContainers(ctx, vessel.ID, profile.Containers)
	if err != nil {
		return e.fail(workflow.ID, fmt.Errorf("REST container scheduling: %w", err))
	}
	if _, err := e.store.update(workflow.ID, func(current *Workflow) {
		current.VesselID = vessel.ID
		current.BerthName = berth.Name
		current.Terminal = berth.Terminal
		current.ContainerCount = len(containers)
		current.Containers = make([]ContainerProgress, 0, len(containers))
		for _, container := range containers {
			current.Containers = append(current.Containers, ContainerProgress{
				ContainerNumber: container.ContainerNumber,
				CargoType:       container.CargoType,
				Status:          container.Status,
				CustomsStatus:   "CLEARED",
				ScheduledAt:     time.Now().UTC(),
			})
		}
		current.Stage = "GraphQL consolidation"
		current.Events = append(current.Events, WorkflowEvent{
			At: time.Now().UTC(), Stage: "Port resource allocation", Status: "COMPLETED",
			Message: fmt.Sprintf("Berth %s at terminal %s allocated; %d container operations scheduled",
				berth.Name, berth.Terminal, len(containers)),
		})
	}); err != nil {
		return fmt.Errorf("persist port allocation: %w", err)
	}

	dashboardVessel := makeDashboardVessel(vessel, berth, containers, profile, eta, alert)
	if err := e.analytics.VerifyVessel(ctx, dashboardVessel); err != nil {
		return e.fail(workflow.ID, fmt.Errorf("GraphQL consolidation check: %w", err))
	}
	if _, err := e.store.update(workflow.ID, func(current *Workflow) {
		current.Status = "COMPLETED"
		current.Stage = "Operation ready"
		current.Events = append(current.Events, WorkflowEvent{
			At: time.Now().UTC(), Stage: "GraphQL consolidation", Status: "COMPLETED",
			Message: "GraphQL aggregates the vessel from REST, customs clearance from SOAP and the berth from this workflow",
		})
	}); err != nil {
		return fmt.Errorf("persist completed workflow: %w", err)
	}
	return nil
}

func (e *WorkflowEngine) record(id, stage, status, message string) error {
	_, err := e.store.update(id, func(workflow *Workflow) {
		workflow.Stage = stage
		workflow.Events = append(workflow.Events, WorkflowEvent{
			At: time.Now().UTC(), Stage: stage, Status: status, Message: message,
		})
	})
	if err != nil {
		return fmt.Errorf("persist workflow stage %q: %w", stage, err)
	}
	return nil
}

func (e *WorkflowEngine) fail(id string, err error) error {
	_, persistErr := e.store.update(id, func(workflow *Workflow) {
		workflow.Status = "FAILED"
		workflow.Stage = "Workflow failed"
		workflow.Error = err.Error()
		workflow.Events = append(workflow.Events, WorkflowEvent{
			At: time.Now().UTC(), Stage: workflow.Stage, Status: "FAILED", Message: err.Error(),
		})
	})
	if persistErr != nil {
		return errors.Join(err, fmt.Errorf("persist workflow failure: %w", persistErr))
	}
	return err
}

func estimateArrival(telemetry *monitoringv1.Telemetry, zone monitoring.ArrivalZone) time.Time {
	distanceKM := haversineKM(telemetry.Latitude, telemetry.Longitude, zone.Latitude, zone.Longitude)
	if telemetry.SpeedKnots <= 0.1 {
		return time.Now().UTC().Add(30 * time.Minute)
	}
	duration := time.Duration(distanceKM / (telemetry.SpeedKnots * 1.852) * float64(time.Hour))
	return time.Now().UTC().Add(duration)
}

func haversineKM(latitude1, longitude1, latitude2, longitude2 float64) float64 {
	const earthRadiusKM = 6371
	latitudeDelta := (latitude2 - latitude1) * math.Pi / 180
	longitudeDelta := (longitude2 - longitude1) * math.Pi / 180
	latitude1Radians := latitude1 * math.Pi / 180
	latitude2Radians := latitude2 * math.Pi / 180
	a := math.Sin(latitudeDelta/2)*math.Sin(latitudeDelta/2) +
		math.Cos(latitude1Radians)*math.Cos(latitude2Radians)*
			math.Sin(longitudeDelta/2)*math.Sin(longitudeDelta/2)
	return 2 * earthRadiusKM * math.Asin(math.Sqrt(a))
}

func cloneProfile(profile VesselProfile) VesselProfile {
	profile.Containers = append([]ContainerManifest(nil), profile.Containers...)
	return profile
}

func makeDashboardVessel(
	vessel PortVessel,
	berth PortBerth,
	portContainers []PortContainer,
	profile VesselProfile,
	eta time.Time,
	alert *monitoringv1.OperationalAlert,
) DashboardVessel {
	dashboard := DashboardVessel{
		ID:               vessel.ID,
		Name:             profile.Name,
		ImoNumber:        profile.IMO,
		Flag:             profile.Flag,
		VesselType:       profile.VesselType,
		Status:           "ARRIVING",
		Eta:              eta.UTC().Format(time.RFC3339),
		CustomsClearance: "CLEARED",
		Berth: &DashboardBerth{
			ID:       berth.ID,
			Name:     berth.Name,
			Terminal: berth.Terminal,
			Status:   berth.Status,
		},
		Containers:     make([]DashboardContainer, 0, len(portContainers)),
		ContainerCount: len(portContainers),
		Trucks:         []DashboardTruck{},
		Alerts:         []DashboardAlert{},
	}
	for _, container := range portContainers {
		dashboard.Containers = append(dashboard.Containers, DashboardContainer{
			ID:              container.ID,
			ContainerNumber: container.ContainerNumber,
			CargoType:       container.CargoType,
			Status:          container.Status,
			CustomsStatus:   "CLEARED",
		})
	}
	if alert != nil {
		vesselID := vessel.ID
		createdAt := time.Now().UTC()
		if alert.DetectedAt != nil && alert.DetectedAt.CheckValid() == nil {
			createdAt = alert.DetectedAt.AsTime().UTC()
		}
		dashboard.Alerts = append(dashboard.Alerts, DashboardAlert{
			ID:        alert.Id,
			VesselID:  &vesselID,
			Message:   alert.Message,
			Severity:  alert.Severity,
			Status:    "ACTIVE",
			CreatedAt: createdAt.Format(time.RFC3339),
		})
	}
	return dashboard
}
