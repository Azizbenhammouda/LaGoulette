package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"portMonitoring/gen/monitoring/v1"
	"portMonitoring/monitoring"

	"google.golang.org/grpc"
)

func main() {
	address := os.Getenv("GRPC_ADDR")
	if address == "" {
		address = ":9004"
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatalf("listen on %s: %v", address, err)
	}

	zone, err := arrivalZoneFromEnvironment()
	if err != nil {
		log.Fatalf("configure arrival zone: %v", err)
	}
	brokers := make([]string, 0)
	for _, broker := range strings.Split(envOrDefault("KAFKA_BROKERS", "localhost:9092"), ",") {
		if broker = strings.TrimSpace(broker); broker != "" {
			brokers = append(brokers, broker)
		}
	}
	if len(brokers) == 0 {
		log.Fatal("KAFKA_BROKERS must contain at least one broker")
	}
	tlsEnabled, err := strconv.ParseBool(envOrDefault("KAFKA_TLS_ENABLED", "false"))
	if err != nil {
		log.Fatalf("KAFKA_TLS_ENABLED must be true or false: %v", err)
	}
	publisher, err := monitoring.NewKafkaAlertPublisher(
		brokers,
		envOrDefault("KAFKA_ALERTS_TOPIC", "monitoring.alerts"),
		tlsEnabled,
	)
	if err != nil {
		log.Fatalf("configure Kafka alert publisher: %v", err)
	}
	defer func() {
		if err := publisher.Close(); err != nil {
			log.Printf("close Kafka alert publisher: %v", err)
		}
	}()
	service, err := monitoring.NewServiceWithArrivalZoneAndPublisher(zone, publisher)
	if err != nil {
		log.Fatalf("configure arrival zone: %v", err)
	}
	server := grpc.NewServer()
	monitoringv1.RegisterPortMonitoringServer(server, service)
	stopped := make(chan os.Signal, 1)
	signal.Notify(stopped, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stopped)

	go func() {
		<-stopped
		gracefulStop := make(chan struct{})
		go func() {
			server.GracefulStop()
			close(gracefulStop)
		}()
		select {
		case <-gracefulStop:
		case <-time.After(10 * time.Second):
			server.Stop()
		}
	}()

	log.Printf("gRPC port monitoring listening on %s", listener.Addr())
	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		log.Fatalf("serve gRPC: %v", err)
	}
}

func envOrDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func arrivalZoneFromEnvironment() (monitoring.ArrivalZone, error) {
	zone := monitoring.DefaultArrivalZone()
	for _, field := range []struct {
		name  string
		value *float64
	}{
		{name: "PORT_LATITUDE", value: &zone.Latitude},
		{name: "PORT_LONGITUDE", value: &zone.Longitude},
		{name: "ARRIVAL_ZONE_RADIUS_KM", value: &zone.RadiusKM},
	} {
		if value := os.Getenv(field.name); value != "" {
			parsed, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return monitoring.ArrivalZone{}, fmt.Errorf("%s must be a number: %w", field.name, err)
			}
			*field.value = parsed
		}
	}
	return zone, nil
}
