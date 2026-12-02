package graph

import (
	"context"
	"time"
)

// Port-Analytics owns no data. Every GraphQL field is resolved from the service
// that is the source of truth for it; these interfaces describe those services.

// PortVessel, PortBerth, PortContainer and PortTruck mirror Port-Management's REST JSON.
type PortVessel struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	IMO        string     `json:"imo"`
	InPort     bool       `json:"status"`
	Flag       string     `json:"flag"`
	VesselType string     `json:"vessel_type"`
	Arrival    *time.Time `json:"arrival"`
	Departure  *time.Time `json:"departure"`
}

type PortBerth struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Terminal string `json:"terminal"`
	Status   string `json:"status"`
}

type PortContainer struct {
	ID              string `json:"id"`
	ContainerNumber string `json:"container_number"`
	VesselID        string `json:"vessel_id"`
	CargoType       string `json:"cargo_type"`
	Status          string `json:"status"`
}

type PortTruck struct {
	ID          string    `json:"id"`
	ContainerID string    `json:"container_id"`
	TruckPlate  string    `json:"truck_plate"`
	DriverName  string    `json:"driver_name"`
	ScheduledAt time.Time `json:"scheduled_at"`
	Status      string    `json:"status"`
}

// WorkflowRecord is the part of an orchestrator workflow snapshot analytics needs:
// it is the only place that links a vessel to its allocated berth and AIS asset.
type WorkflowRecord struct {
	AssetID   string    `json:"assetId"`
	VesselID  string    `json:"vesselId"`
	IMO       string    `json:"imo"`
	Status    string    `json:"status"`
	BerthName string    `json:"berthName"`
	Terminal  string    `json:"terminal"`
	ETA       time.Time `json:"eta"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CustomsRecord is the latest Douane declaration state for a vessel.
type CustomsRecord struct {
	Found           bool   // vessel known to customs
	HasDeclaration  bool   // at least one declaration submitted
	CustomsStatus   string // SUBMITTED | VERIFIED
	ClearanceStatus string // PENDING | CLEARED
}

// MonitoringAlert is an operational alert received from Port-Monitoring over gRPC.
type MonitoringAlert struct {
	ID         string
	AssetID    string
	Severity   string
	Code       string
	Message    string
	DetectedAt time.Time
}

type PortManagementSource interface {
	Vessels(context.Context) ([]PortVessel, error)
	Berths(context.Context) ([]PortBerth, error)
	Containers(context.Context) ([]PortContainer, error)
	Trucks(context.Context) ([]PortTruck, error)
}

type WorkflowSource interface {
	Workflows(context.Context) ([]WorkflowRecord, error)
}

type CustomsSource interface {
	VesselCustoms(ctx context.Context, imo string) (CustomsRecord, error)
}

type AlertSource interface {
	RecentAlerts() []MonitoringAlert
}

type Sources struct {
	Port      PortManagementSource
	Workflows WorkflowSource
	Customs   CustomsSource
	Alerts    AlertSource
}
