package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func main() {
	address := os.Getenv("GRPC_ADDR")
	if address == "" {
		address = "localhost:9004"
	}
	connection, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("connect to monitoring service: %v", err)
	}
	defer connection.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client := monitoringv1.NewPortMonitoringClient(connection)
	alerts, err := client.SubscribeAlerts(ctx, &monitoringv1.SubscribeAlertsRequest{})
	if err != nil {
		log.Fatalf("subscribe to alerts: %v", err)
	}
	alertErrors := make(chan error, 1)
	go func() {
		for {
			alert, err := alerts.Recv()
			if err != nil {
				if !errors.Is(err, context.Canceled) && ctx.Err() == nil {
					alertErrors <- err
				}
				return
			}
			fmt.Printf("ALERT [%s] %s: %s\n", alert.Severity, alert.Code, alert.Message)
		}
	}()

	if _, err := alerts.Header(); err != nil {
		log.Fatalf("establish alert subscription: %v", err)
	}
	stream, err := client.StreamTelemetry(ctx)
	if err != nil {
		log.Fatalf("start telemetry stream: %v", err)
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	var sequence uint64
	for {
		select {
		case <-ctx.Done():
			summary, err := stream.CloseAndRecv()
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("close telemetry stream: %v", err)
				return
			}
			if summary != nil {
				log.Printf("telemetry stream closed: accepted=%d alerts=%d", summary.AcceptedCount, summary.AlertCount)
			}
			return
		case err := <-alertErrors:
			log.Fatalf("alert stream: %v", err)
		case <-ticker.C:
			for _, telemetry := range simulatedReadings(sequence) {
				if err := stream.Send(telemetry); err != nil {
					log.Fatalf("send telemetry: %v", err)
				}
				fmt.Printf("telemetry %s type=%s speed=%.1f knots status=%s activity=%s\n",
					telemetry.AssetId,
					telemetry.AssetType,
					telemetry.SpeedKnots,
					telemetry.EquipmentStatus,
					telemetry.Activity)
			}
			sequence++
		}
	}
}

func simulatedReadings(sequence uint64) []*monitoringv1.Telemetry {
	now := timestamppb.Now()
	vesselSpeed := 8.0
	switch sequence % 8 {
	case 4, 5, 6:
		vesselSpeed = 0
	}
	craneStatus := "ACTIVE"
	if sequence%20 == 10 {
		craneStatus = "FAULT"
	}
	return []*monitoringv1.Telemetry{
		{
			AssetId:        "MSC-042",
			AssetType:      monitoringv1.AssetType_ASSET_TYPE_VESSEL,
			ObservedAt:     now,
			Latitude:       51.95 + float64(sequence%100)*0.001,
			Longitude:      3.2,
			SpeedKnots:     vesselSpeed,
			HeadingDegrees: 90,
			Activity:       "APPROACHING",
		},
		{
			AssetId:        "TRUCK-017",
			AssetType:      monitoringv1.AssetType_ASSET_TYPE_TRUCK,
			ObservedAt:     now,
			Latitude:       51.96,
			Longitude:      3.21 + float64(sequence%100)*0.001,
			SpeedKnots:     12,
			HeadingDegrees: 45,
			Activity:       "MOVING_CONTAINER",
		},
		{
			AssetId:         "CRANE-03",
			AssetType:       monitoringv1.AssetType_ASSET_TYPE_CRANE,
			ObservedAt:      now,
			EquipmentStatus: craneStatus,
			Activity:        "UNLOADING",
		},
	}
}
