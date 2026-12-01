package main

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	monitoring "portMonitoring/monitoring"
)

type Config struct {
	ListenAddress     string
	MonitoringAddress string
	RESTBaseURL       string
	SOAPEndpoint      string
	GraphQLURL        string
	GraphQLSyncURL    string
	ArrivalZone       monitoring.ArrivalZone
	DemoMode          bool
	DefaultBerthName  string
	DefaultTerminal   string
	DefaultProfile    VesselProfile
}

func loadConfig() (Config, error) {
	zone := monitoring.DefaultArrivalZone()
	fields := []struct {
		name  string
		value *float64
	}{
		{name: "PORT_LATITUDE", value: &zone.Latitude},
		{name: "PORT_LONGITUDE", value: &zone.Longitude},
		{name: "ARRIVAL_ZONE_RADIUS_KM", value: &zone.RadiusKM},
	}
	for _, field := range fields {
		if value := strings.TrimSpace(os.Getenv(field.name)); value != "" {
			parsed, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return Config{}, fmt.Errorf("%s must be numeric: %w", field.name, err)
			}
			*field.value = parsed
		}
	}
	if _, err := monitoring.NewServiceWithArrivalZone(zone); err != nil {
		return Config{}, err
	}

	containerCount := 3
	if value := strings.TrimSpace(os.Getenv("DEMO_CONTAINER_COUNT")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 100 {
			return Config{}, fmt.Errorf("DEMO_CONTAINER_COUNT must be between 1 and 100")
		}
		containerCount = parsed
	}
	imo := envOrDefault("DEMO_VESSEL_IMO", "1234567")
	profile := VesselProfile{
		AssetID:           envOrDefault("DEMO_VESSEL_ID", "MSC-042"),
		IMO:               imo,
		Name:              envOrDefault("DEMO_VESSEL_NAME", "MSC-042"),
		Flag:              envOrDefault("DEMO_VESSEL_FLAG", "Panama"),
		VesselType:        envOrDefault("DEMO_VESSEL_TYPE", "Container Ship"),
		CargoDescription:  envOrDefault("DEMO_CARGO_DESCRIPTION", "General cargo containers"),
		DocumentReference: envOrDefault("DEMO_DOCUMENT_REFERENCE", "DOC-MSC-042"),
	}
	for index := 1; index <= containerCount; index++ {
		profile.Containers = append(profile.Containers, ContainerManifest{
			ContainerNumber: fmt.Sprintf("SPT%s%02d", imo, index),
			CargoType:       "GENERAL",
		})
	}

	cfg := Config{
		ListenAddress:     envOrDefault("PORT", ":9005"),
		MonitoringAddress: envOrDefault("MONITORING_GRPC_ADDR", "localhost:9004"),
		RESTBaseURL:       strings.TrimRight(envOrDefault("REST_BASE_URL", "http://localhost:9001"), "/"),
		SOAPEndpoint:      strings.TrimRight(envOrDefault("SOAP_ENDPOINT", "http://localhost:9003/ws"), "/"),
		GraphQLURL:        envOrDefault("GRAPHQL_URL", "http://localhost:9002/query"),
		GraphQLSyncURL:    envOrDefault("GRAPHQL_SYNC_URL", "http://localhost:9002/internal/workflows/vessel"),
		ArrivalZone:       zone,
		DefaultBerthName:  envOrDefault("DEFAULT_BERTH_NAME", "Berth-A1"),
		DefaultTerminal:   envOrDefault("DEFAULT_TERMINAL", "Container Terminal"),
		DefaultProfile:    profile,
	}
	if value := strings.TrimSpace(os.Getenv("DEMO_MODE")); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("DEMO_MODE must be true or false: %w", err)
		}
		cfg.DemoMode = enabled
	}
	for name, address := range map[string]string{
		"REST_BASE_URL":    cfg.RESTBaseURL,
		"SOAP_ENDPOINT":    cfg.SOAPEndpoint,
		"GRAPHQL_URL":      cfg.GraphQLURL,
		"GRAPHQL_SYNC_URL": cfg.GraphQLSyncURL,
	} {
		parsed, err := url.ParseRequestURI(address)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return Config{}, fmt.Errorf("%s must be an absolute HTTP or HTTPS URL", name)
		}
	}
	if strings.TrimSpace(cfg.MonitoringAddress) == "" || strings.TrimSpace(cfg.ListenAddress) == "" {
		return Config{}, fmt.Errorf("PORT and MONITORING_GRPC_ADDR cannot be empty")
	}
	if err := validateProfile(profile); err != nil {
		return Config{}, fmt.Errorf("invalid demo vessel profile: %w", err)
	}
	return cfg, nil
}

func envOrDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
