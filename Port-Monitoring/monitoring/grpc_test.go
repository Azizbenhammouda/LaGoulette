package monitoring

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestGRPCStreamsTelemetryAndPushesAlerts(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	service, err := NewServiceWithArrivalZone(ArrivalZone{Latitude: 0, Longitude: 0, RadiusKM: 1})
	if err != nil {
		t.Fatal(err)
	}
	monitoringv1.RegisterPortMonitoringServer(server, service)
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	connection, err := grpc.DialContext(
		ctx,
		"bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()

	client := monitoringv1.NewPortMonitoringClient(connection)
	alertStream, err := client.SubscribeAlerts(ctx, &monitoringv1.SubscribeAlertsRequest{AssetId: "MSC-042"})
	if err != nil {
		t.Fatal(err)
	}
	waitForSubscribers(t, service, 1)

	telemetryStream, err := client.StreamTelemetry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	moving := &monitoringv1.Telemetry{
		AssetId:    "MSC-042",
		AssetType:  monitoringv1.AssetType_ASSET_TYPE_VESSEL,
		ObservedAt: timestamppb.Now(),
		Latitude:   51.95,
		Longitude:  3.2,
		SpeedKnots: 8,
	}
	stopped := &monitoringv1.Telemetry{
		AssetId:    "MSC-042",
		AssetType:  monitoringv1.AssetType_ASSET_TYPE_VESSEL,
		ObservedAt: timestamppb.New(moving.ObservedAt.AsTime().Add(time.Second)),
		Latitude:   51.96,
		Longitude:  3.2,
	}
	if err := telemetryStream.Send(moving); err != nil {
		t.Fatal(err)
	}
	if err := telemetryStream.Send(stopped); err != nil {
		t.Fatal(err)
	}
	summary, err := telemetryStream.CloseAndRecv()
	if err != nil {
		t.Fatal(err)
	}
	if summary.AcceptedCount != 2 || summary.AlertCount != 1 {
		t.Fatalf("unexpected ingest summary: %+v", summary)
	}

	alert, err := alertStream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if alert.Code != "VESSEL_STOPPED_UNEXPECTEDLY" || alert.AssetId != "MSC-042" {
		t.Fatalf("unexpected operational alert: %+v", alert)
	}

	latest, err := client.GetLatestTelemetry(ctx, &monitoringv1.GetLatestTelemetryRequest{AssetId: "MSC-042"})
	if err != nil {
		t.Fatal(err)
	}
	if latest.SpeedKnots != 0 || !latest.ObservedAt.AsTime().Equal(stopped.ObservedAt.AsTime()) {
		t.Fatalf("unexpected latest telemetry: %+v", latest)
	}
}

func TestProcessTelemetryEmitsOneAlertWhenVesselEntersArrivalZone(t *testing.T) {
	zone := ArrivalZone{Latitude: 51.95, Longitude: 3.2, RadiusKM: 5}
	service, err := NewServiceWithArrivalZone(zone)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	outside := &monitoringv1.Telemetry{
		AssetId:    "MSC-042",
		AssetType:  monitoringv1.AssetType_ASSET_TYPE_VESSEL,
		ObservedAt: timestamppb.New(now),
		Latitude:   52.1,
		Longitude:  3.2,
		SpeedKnots: 8,
	}
	inside := proto.Clone(outside).(*monitoringv1.Telemetry)
	inside.ObservedAt = timestamppb.New(now.Add(time.Second))
	inside.Latitude = 51.97

	if alert, err := service.ProcessTelemetry(outside); err != nil || alert != nil {
		t.Fatalf("outside reading should not emit an arrival alert, got alert=%+v err=%v", alert, err)
	}
	alert, err := service.ProcessTelemetry(inside)
	if err != nil {
		t.Fatal(err)
	}
	if alert == nil || alert.Code != "VESSEL_ARRIVAL_ZONE_ENTERED" || alert.AssetId != inside.AssetId {
		t.Fatalf("expected arrival-zone event, got %+v", alert)
	}

	stillInside := proto.Clone(inside).(*monitoringv1.Telemetry)
	stillInside.ObservedAt = timestamppb.New(now.Add(2 * time.Second))
	stillInside.Latitude = zone.Latitude
	if duplicate, err := service.ProcessTelemetry(stillInside); err != nil || duplicate != nil {
		t.Fatalf("remaining inside the zone should not repeat arrival event, got alert=%+v err=%v", duplicate, err)
	}
}

func TestProcessTelemetryValidatesAndDetectsEquipmentFaults(t *testing.T) {
	service := NewService()
	now := time.Now()
	invalid := &monitoringv1.Telemetry{
		AssetId:    "TRUCK-1",
		AssetType:  monitoringv1.AssetType_ASSET_TYPE_TRUCK,
		ObservedAt: timestamppb.New(now),
		Latitude:   100,
		Longitude:  0,
	}
	if _, err := service.ProcessTelemetry(invalid); err == nil {
		t.Fatal("expected invalid GPS coordinates to be rejected")
	}

	crane := &monitoringv1.Telemetry{
		AssetId:         "CRANE-1",
		AssetType:       monitoringv1.AssetType_ASSET_TYPE_CRANE,
		ObservedAt:      timestamppb.New(now),
		EquipmentStatus: "fault",
	}
	alert, err := service.ProcessTelemetry(crane)
	if err != nil {
		t.Fatal(err)
	}
	if alert == nil || alert.Code != "CRANE_FAULT" || alert.Severity != "CRITICAL" {
		t.Fatalf("expected a critical crane fault alert, got %+v", alert)
	}
	repeatedFault := &monitoringv1.Telemetry{
		AssetId:         crane.AssetId,
		AssetType:       crane.AssetType,
		ObservedAt:      timestamppb.New(now.Add(time.Second)),
		EquipmentStatus: crane.EquipmentStatus,
	}
	if repeatedAlert, err := service.ProcessTelemetry(repeatedFault); err != nil || repeatedAlert != nil {
		t.Fatalf("repeated fault should not create duplicate alert, got alert=%+v err=%v", repeatedAlert, err)
	}

	outOfOrder := &monitoringv1.Telemetry{
		AssetId:    "CRANE-1",
		AssetType:  monitoringv1.AssetType_ASSET_TYPE_CRANE,
		ObservedAt: timestamppb.New(now.Add(-time.Second)),
	}
	if _, err := service.ProcessTelemetry(outOfOrder); err == nil {
		t.Fatal("expected out-of-order telemetry to be rejected")
	}
}

func TestProcessTelemetryDoesNotAdvanceWhenKafkaAlertPublishFails(t *testing.T) {
	publisher := &fakeAlertPublisher{err: errors.New("broker unavailable")}
	service, err := NewServiceWithArrivalZoneAndPublisher(
		ArrivalZone{Latitude: 0, Longitude: 0, RadiusKM: 1},
		publisher,
	)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	outside := &monitoringv1.Telemetry{
		AssetId:    "MSC-042",
		AssetType:  monitoringv1.AssetType_ASSET_TYPE_VESSEL,
		ObservedAt: timestamppb.New(now),
		Latitude:   2,
		Longitude:  2,
	}
	inside := proto.Clone(outside).(*monitoringv1.Telemetry)
	inside.ObservedAt = timestamppb.New(now.Add(time.Second))
	inside.Latitude = 0
	inside.Longitude = 0
	if _, err := service.ProcessTelemetry(outside); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ProcessTelemetry(inside); err == nil {
		t.Fatal("expected the Kafka publication error to be returned")
	}
	latest, ok := service.LatestTelemetry(outside.AssetId)
	if !ok || latest.ObservedAt.AsTime() != outside.ObservedAt.AsTime() {
		t.Fatalf("failed publication advanced latest telemetry: %+v", latest)
	}

	publisher.err = nil
	alert, err := service.ProcessTelemetry(inside)
	if err != nil {
		t.Fatal(err)
	}
	if alert == nil || alert.Code != "VESSEL_ARRIVAL_ZONE_ENTERED" || len(publisher.alerts) != 1 ||
		publisher.alerts[0].Id != alert.Id || len(publisher.attemptedIDs) != 2 ||
		publisher.attemptedIDs[0] != publisher.attemptedIDs[1] {
		t.Fatalf("retry did not publish the arrival alert: alert=%+v published=%d", alert, len(publisher.alerts))
	}
}

type fakeAlertPublisher struct {
	err          error
	alerts       []*monitoringv1.OperationalAlert
	attemptedIDs []string
}

func (p *fakeAlertPublisher) PublishAlert(_ context.Context, alert *monitoringv1.OperationalAlert) error {
	p.attemptedIDs = append(p.attemptedIDs, alert.Id)
	if p.err != nil {
		return p.err
	}
	p.alerts = append(p.alerts, proto.Clone(alert).(*monitoringv1.OperationalAlert))
	return nil
}

func waitForSubscribers(t *testing.T, service *Service, count int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		service.mu.Lock()
		actual := len(service.subscribers)
		service.mu.Unlock()
		if actual >= count {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("expected %d alert subscribers to connect", count)
}
