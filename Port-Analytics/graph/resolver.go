package graph

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require
// here.

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"portAnalytics/graph/model"
)

// Resolver aggregates the other SmartPort services into one GraphQL API.
// It stores nothing: each query reads the current state from the owning service.
type Resolver struct {
	sources Sources
}

func NewResolver(sources Sources) *Resolver {
	return &Resolver{sources: sources}
}

/* ---------- per-request snapshot ---------- */

type snapshotKey struct{}

// WithSnapshot gives one GraphQL operation its own cache, so a query that touches
// many vessels still calls each upstream service once.
func (r *Resolver) WithSnapshot(ctx context.Context) context.Context {
	return context.WithValue(ctx, snapshotKey{}, &snapshot{resolver: r, customs: map[string]*lazy[CustomsRecord]{}})
}

func (r *Resolver) data(ctx context.Context) *snapshot {
	if s, ok := ctx.Value(snapshotKey{}).(*snapshot); ok && s.resolver == r {
		return s
	}
	return &snapshot{resolver: r, customs: map[string]*lazy[CustomsRecord]{}}
}

type lazy[T any] struct {
	once  sync.Once
	value T
	err   error
}

func (l *lazy[T]) get(load func() (T, error)) (T, error) {
	l.once.Do(func() { l.value, l.err = load() })
	return l.value, l.err
}

type snapshot struct {
	resolver   *Resolver
	vessels    lazy[[]PortVessel]
	berths     lazy[[]PortBerth]
	containers lazy[[]PortContainer]
	trucks     lazy[[]PortTruck]
	workflows  lazy[[]WorkflowRecord]
	customsMu  sync.Mutex
	customs    map[string]*lazy[CustomsRecord]
}

func (s *snapshot) Vessels(ctx context.Context) ([]PortVessel, error) {
	return s.vessels.get(func() ([]PortVessel, error) { return s.resolver.sources.Port.Vessels(ctx) })
}

func (s *snapshot) Berths(ctx context.Context) ([]PortBerth, error) {
	return s.berths.get(func() ([]PortBerth, error) { return s.resolver.sources.Port.Berths(ctx) })
}

func (s *snapshot) Containers(ctx context.Context) ([]PortContainer, error) {
	return s.containers.get(func() ([]PortContainer, error) { return s.resolver.sources.Port.Containers(ctx) })
}

func (s *snapshot) Trucks(ctx context.Context) ([]PortTruck, error) {
	return s.trucks.get(func() ([]PortTruck, error) { return s.resolver.sources.Port.Trucks(ctx) })
}

// Workflows degrades to an empty list: without the orchestrator, vessels are still
// listed, only their berth link and ETA are unknown.
func (s *snapshot) Workflows(ctx context.Context) []WorkflowRecord {
	records, err := s.workflows.get(func() ([]WorkflowRecord, error) {
		if s.resolver.sources.Workflows == nil {
			return nil, nil
		}
		return s.resolver.sources.Workflows.Workflows(ctx)
	})
	if err != nil {
		log.Printf("orchestrator workflows unavailable: %v", err)
		return nil
	}
	return records
}

func (s *snapshot) Customs(ctx context.Context, imo string) (CustomsRecord, error) {
	s.customsMu.Lock()
	entry, ok := s.customs[imo]
	if !ok {
		entry = &lazy[CustomsRecord]{}
		s.customs[imo] = entry
	}
	s.customsMu.Unlock()
	return entry.get(func() (CustomsRecord, error) {
		if s.resolver.sources.Customs == nil {
			return CustomsRecord{}, nil
		}
		return s.resolver.sources.Customs.VesselCustoms(ctx, imo)
	})
}

/* ---------- derived views ---------- */

// latestWorkflow returns the most recent workflow for a vessel (by REST id or IMO).
func latestWorkflow(workflows []WorkflowRecord, vessel PortVessel) *WorkflowRecord {
	var latest *WorkflowRecord
	for i := range workflows {
		w := &workflows[i]
		if w.VesselID != vessel.ID && (w.IMO == "" || w.IMO != vessel.IMO) {
			continue
		}
		if latest == nil || w.UpdatedAt.After(latest.UpdatedAt) {
			latest = w
		}
	}
	return latest
}

// vesselStatus maps Port-Management's in-port flag and timestamps to the analytics lifecycle.
func vesselStatus(v PortVessel) string {
	switch {
	case !v.InPort && v.Departure != nil:
		return "DEPARTED"
	case v.InPort && v.Arrival != nil:
		return "DOCKED"
	case v.InPort:
		return "ARRIVING"
	default:
		return "REGISTERED"
	}
}

func formatTime(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	value := t.UTC().Format(time.RFC3339)
	return &value
}

func optional(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

func (s *snapshot) buildVessel(ctx context.Context, v PortVessel) *model.Vessel {
	status := vesselStatus(v)
	vessel := &model.Vessel{
		ID:         v.ID,
		Name:       v.Name,
		ImoNumber:  v.IMO,
		Flag:       optional(v.Flag),
		VesselType: optional(v.VesselType),
		Status:     status,
		Eta:        formatTime(v.Arrival),
		Departure:  formatTime(v.Departure),
	}
	workflow := latestWorkflow(s.Workflows(ctx), v)
	if workflow == nil {
		return vessel
	}
	// The latest arrival workflow's estimate is more current than the vessel's
	// first registration time.
	if !workflow.ETA.IsZero() {
		vessel.Eta = formatTime(&workflow.ETA)
	}
	// A departed vessel no longer holds the berth its workflow allocated.
	if workflow.BerthName != "" && status != "DEPARTED" {
		vessel.Berth = &model.Berth{ID: workflow.BerthName, Name: workflow.BerthName, Terminal: workflow.Terminal, Status: "unknown"}
		if berths, err := s.Berths(ctx); err == nil {
			for _, b := range berths {
				if b.Name == workflow.BerthName {
					vessel.Berth = &model.Berth{ID: b.ID, Name: b.Name, Terminal: b.Terminal, Status: b.Status}
					break
				}
			}
		}
	}
	return vessel
}

// clearance summarises Douane's view of a vessel. Customs being unreachable must not
// break the whole query, so that case is reported as UNAVAILABLE.
func (s *snapshot) clearance(ctx context.Context, imo string) string {
	record, err := s.Customs(ctx, imo)
	switch {
	case err != nil:
		log.Printf("customs lookup for IMO %s failed: %v", imo, err)
		return "UNAVAILABLE"
	case !record.Found || !record.HasDeclaration:
		return "NONE"
	case strings.EqualFold(record.ClearanceStatus, "CLEARED"):
		return "CLEARED"
	case strings.EqualFold(record.CustomsStatus, "VERIFIED"):
		return "VERIFIED"
	default:
		return "PENDING"
	}
}

// assetVessels maps AIS asset IDs to Port-Management vessel IDs using workflow records.
func (s *snapshot) assetVessels(ctx context.Context) map[string]string {
	result := map[string]string{}
	for _, w := range s.Workflows(ctx) {
		if w.AssetID != "" && w.VesselID != "" {
			result[w.AssetID] = w.VesselID
		}
	}
	return result
}

func toModelAlert(a MonitoringAlert, vesselID string) *model.OperationalAlert {
	return &model.OperationalAlert{
		ID:        a.ID,
		VesselID:  optional(vesselID),
		Message:   a.Message,
		Severity:  a.Severity,
		Status:    "ACTIVE",
		CreatedAt: a.DetectedAt.UTC().Format(time.RFC3339),
	}
}
