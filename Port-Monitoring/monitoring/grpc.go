package monitoring

import (
	"context"
	"errors"
	"io"
	"log"
	"strings"

	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func (s *Service) StreamTelemetry(stream monitoringv1.PortMonitoring_StreamTelemetryServer) error {
	var acceptedCount uint64
	var alertCount uint64
	for {
		telemetry, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return stream.SendAndClose(&monitoringv1.IngestSummary{
				AcceptedCount: acceptedCount,
				AlertCount:    alertCount,
			})
		}
		if err != nil {
			return err
		}
		alert, err := s.ProcessTelemetry(telemetry)
		if err != nil {
			log.Printf("reject telemetry stream (asset %q): %v", telemetry.GetAssetId(), err)
			if isAlertPublishError(err) {
				return status.Errorf(codes.Unavailable, "alert event could not be published: %v", err)
			}
			return status.Errorf(codes.InvalidArgument, "invalid telemetry: %v", err)
		}
		acceptedCount++
		if alert != nil {
			alertCount++
		}
	}
}

func (s *Service) SubscribeAlerts(
	request *monitoringv1.SubscribeAlertsRequest,
	stream monitoringv1.PortMonitoring_SubscribeAlertsServer,
) error {
	if request == nil {
		return status.Error(codes.InvalidArgument, "subscription request is required")
	}
	subscriptionID, alerts := s.subscribe(strings.TrimSpace(request.AssetId))
	defer s.unsubscribe(subscriptionID)
	if err := stream.SendHeader(metadata.Pairs("monitoring-ready", "true")); err != nil {
		return err
	}

	for {
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case alert := <-alerts:
			if err := stream.Send(alert); err != nil {
				return err
			}
		}
	}
}

func (s *Service) GetLatestTelemetry(
	_ context.Context,
	request *monitoringv1.GetLatestTelemetryRequest,
) (*monitoringv1.Telemetry, error) {
	if request == nil || strings.TrimSpace(request.AssetId) == "" {
		return nil, status.Error(codes.InvalidArgument, "asset_id is required")
	}
	telemetry, ok := s.LatestTelemetry(request.AssetId)
	if !ok {
		return nil, status.Errorf(codes.NotFound, "no telemetry found for asset %q", request.AssetId)
	}
	return telemetry, nil
}
