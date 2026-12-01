package monitoring

import (
	"fmt"
	"math"
	"strings"
	"sync"

	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
)

const (
	maxVesselSpeedKnots = 50.0
	maxTruckSpeedKnots  = 90.0
)

type Service struct {
	monitoringv1.UnimplementedPortMonitoringServer

	mu          sync.Mutex
	latest      map[string]*monitoringv1.Telemetry
	subscribers map[uint64]alertSubscriber
	nextSubID   uint64
}

type alertSubscriber struct {
	assetID string
	alerts  chan *monitoringv1.OperationalAlert
}

func NewService() *Service {
	return &Service{
		latest:      make(map[string]*monitoringv1.Telemetry),
		subscribers: make(map[uint64]alertSubscriber),
	}
}

func (s *Service) ProcessTelemetry(input *monitoringv1.Telemetry) (*monitoringv1.OperationalAlert, error) {
	if err := validateTelemetry(input); err != nil {
		return nil, err
	}
	telemetry := proto.Clone(input).(*monitoringv1.Telemetry)
	telemetry.AssetId = strings.TrimSpace(telemetry.AssetId)
	telemetry.EquipmentStatus = strings.ToUpper(strings.TrimSpace(telemetry.EquipmentStatus))

	s.mu.Lock()
	defer s.mu.Unlock()

	previous := s.latest[telemetry.AssetId]
	if previous != nil && telemetry.ObservedAt.AsTime().Before(previous.ObservedAt.AsTime()) {
		return nil, fmt.Errorf("telemetry for asset %q is older than its latest observation", telemetry.AssetId)
	}
	s.latest[telemetry.AssetId] = telemetry

	alert := detectAlert(previous, telemetry)
	if alert != nil {
		alert.Id = uuid.NewString()
		for _, subscriber := range s.subscribers {
			if subscriber.assetID == "" || subscriber.assetID == alert.AssetId {
				select {
				case subscriber.alerts <- proto.Clone(alert).(*monitoringv1.OperationalAlert):
				default:
					select {
					case <-subscriber.alerts:
					default:
					}
					select {
					case subscriber.alerts <- proto.Clone(alert).(*monitoringv1.OperationalAlert):
					default:
					}
				}
			}
		}
	}
	return alert, nil
}

func (s *Service) LatestTelemetry(assetID string) (*monitoringv1.Telemetry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	telemetry, ok := s.latest[strings.TrimSpace(assetID)]
	if !ok {
		return nil, false
	}
	return proto.Clone(telemetry).(*monitoringv1.Telemetry), true
}

func (s *Service) subscribe(assetID string) (uint64, <-chan *monitoringv1.OperationalAlert) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.nextSubID++
	alerts := make(chan *monitoringv1.OperationalAlert, 32)
	s.subscribers[s.nextSubID] = alertSubscriber{assetID: strings.TrimSpace(assetID), alerts: alerts}
	return s.nextSubID, alerts
}

func (s *Service) unsubscribe(id uint64) {
	s.mu.Lock()
	delete(s.subscribers, id)
	s.mu.Unlock()
}

func validateTelemetry(telemetry *monitoringv1.Telemetry) error {
	if telemetry == nil {
		return fmt.Errorf("telemetry is required")
	}
	if strings.TrimSpace(telemetry.AssetId) == "" {
		return fmt.Errorf("asset_id is required")
	}
	switch telemetry.AssetType {
	case monitoringv1.AssetType_ASSET_TYPE_VESSEL, monitoringv1.AssetType_ASSET_TYPE_TRUCK,
		monitoringv1.AssetType_ASSET_TYPE_CRANE:
	default:
		return fmt.Errorf("asset_type must be vessel, truck, or crane")
	}
	if telemetry.ObservedAt == nil || telemetry.ObservedAt.CheckValid() != nil {
		return fmt.Errorf("observed_at must be a valid timestamp")
	}
	for _, value := range []float64{
		telemetry.Latitude,
		telemetry.Longitude,
		telemetry.SpeedKnots,
		telemetry.HeadingDegrees,
	} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("telemetry measurements must be finite numbers")
		}
	}
	if telemetry.SpeedKnots < 0 {
		return fmt.Errorf("speed_knots cannot be negative")
	}
	if telemetry.HeadingDegrees < 0 || telemetry.HeadingDegrees >= 360 {
		return fmt.Errorf("heading_degrees must be between 0 and 360")
	}
	if telemetry.AssetType == monitoringv1.AssetType_ASSET_TYPE_VESSEL ||
		telemetry.AssetType == monitoringv1.AssetType_ASSET_TYPE_TRUCK {
		if telemetry.Latitude < -90 || telemetry.Latitude > 90 {
			return fmt.Errorf("latitude must be between -90 and 90")
		}
		if telemetry.Longitude < -180 || telemetry.Longitude > 180 {
			return fmt.Errorf("longitude must be between -180 and 180")
		}
	}
	return nil
}

func detectAlert(
	previous *monitoringv1.Telemetry,
	current *monitoringv1.Telemetry,
) *monitoringv1.OperationalAlert {
	alert := &monitoringv1.OperationalAlert{
		AssetId:    current.AssetId,
		AssetType:  current.AssetType,
		Severity:   "WARNING",
		DetectedAt: current.ObservedAt,
	}
	switch current.AssetType {
	case monitoringv1.AssetType_ASSET_TYPE_VESSEL:
		if current.SpeedKnots > maxVesselSpeedKnots &&
			(previous == nil || previous.SpeedKnots <= maxVesselSpeedKnots) {
			alert.Code = "VESSEL_SPEED_ABNORMAL"
			alert.Severity = "CRITICAL"
			alert.Message = fmt.Sprintf("Vessel %s reports an abnormal speed of %.1f knots", current.AssetId, current.SpeedKnots)
			return alert
		}
		if previous != nil && previous.SpeedKnots > 1 && current.SpeedKnots <= 0.1 {
			alert.Code = "VESSEL_STOPPED_UNEXPECTEDLY"
			alert.Message = fmt.Sprintf("Vessel %s stopped unexpectedly after moving at %.1f knots", current.AssetId, previous.SpeedKnots)
			return alert
		}
	case monitoringv1.AssetType_ASSET_TYPE_TRUCK:
		if current.SpeedKnots > maxTruckSpeedKnots &&
			(previous == nil || previous.SpeedKnots <= maxTruckSpeedKnots) {
			alert.Code = "TRUCK_SPEED_ABNORMAL"
			alert.Severity = "CRITICAL"
			alert.Message = fmt.Sprintf("Truck %s reports an abnormal speed of %.1f knots", current.AssetId, current.SpeedKnots)
			return alert
		}
	case monitoringv1.AssetType_ASSET_TYPE_CRANE:
		switch current.EquipmentStatus {
		case "FAULT":
			if previous == nil || previous.EquipmentStatus != "FAULT" {
				alert.Code = "CRANE_FAULT"
				alert.Severity = "CRITICAL"
				alert.Message = fmt.Sprintf("Crane %s reports an equipment fault", current.AssetId)
				return alert
			}
		case "OFFLINE":
			if previous == nil || previous.EquipmentStatus != "OFFLINE" {
				alert.Code = "CRANE_OFFLINE"
				alert.Message = fmt.Sprintf("Crane %s has gone offline", current.AssetId)
				return alert
			}
		}
	}
	return nil
}
