package main

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	monitoring "portMonitoring/monitoring"
)

type Config struct {
	ListenAddress     string
	MonitoringAddress string
	RESTBaseURL       string
	SOAPEndpoint      string
	GraphQLURL        string
	PostgresConfig    string
	RedisAddress      string
	RedisPassword     string
	RedisTLSEnabled   bool
	RedisCacheTTL     time.Duration
	AlertDedupTTL     time.Duration
	KafkaBrokers      []string
	KafkaAlertsTopic  string
	KafkaEventsTopic  string
	KafkaGroupID      string
	KafkaTLSEnabled   bool
	// Used when the orchestrator creates its topics at startup.
	KafkaTopicPartitions   int
	KafkaReplicationFactor int
	ArrivalZone            monitoring.ArrivalZone
	DemoMode               bool
	DefaultBerthName       string
	DefaultTerminal        string
	DefaultProfile         VesselProfile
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
		ListenAddress:          envOrDefault("PORT", ":9005"),
		MonitoringAddress:      envOrDefault("MONITORING_GRPC_ADDR", "localhost:9004"),
		RESTBaseURL:            strings.TrimRight(envOrDefault("REST_BASE_URL", "http://localhost:9001"), "/"),
		SOAPEndpoint:           strings.TrimRight(envOrDefault("SOAP_ENDPOINT", "http://localhost:9003/ws"), "/"),
		GraphQLURL:             envOrDefault("GRAPHQL_URL", "http://localhost:9002/query"),
		PostgresConfig:         strings.TrimSpace(os.Getenv("POSTGRES_CONFIG")),
		RedisAddress:           envOrDefault("REDIS_ADDR", "localhost:6379"),
		RedisPassword:          strings.TrimSpace(os.Getenv("REDIS_PASSWORD")),
		RedisCacheTTL:          60 * time.Second,
		AlertDedupTTL:          24 * time.Hour,
		KafkaBrokers:           splitList(envOrDefault("KAFKA_BROKERS", "localhost:9092")),
		KafkaAlertsTopic:       envOrDefault("KAFKA_ALERTS_TOPIC", "monitoring.alerts"),
		KafkaEventsTopic:       envOrDefault("KAFKA_WORKFLOW_EVENTS_TOPIC", "workflow.events"),
		KafkaGroupID:           envOrDefault("KAFKA_CONSUMER_GROUP", "smartport-orchestrator"),
		KafkaTopicPartitions:   3,
		KafkaReplicationFactor: 1,
		ArrivalZone:            zone,
		DefaultBerthName:       envOrDefault("DEFAULT_BERTH_NAME", "Berth-A1"),
		DefaultTerminal:        envOrDefault("DEFAULT_TERMINAL", "Container Terminal"),
		DefaultProfile:         profile,
	}
	if value := strings.TrimSpace(os.Getenv("DEMO_MODE")); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("DEMO_MODE must be true or false: %w", err)
		}
		cfg.DemoMode = enabled
	}
	if value := strings.TrimSpace(os.Getenv("REDIS_CACHE_TTL")); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("REDIS_CACHE_TTL must be a positive duration")
		}
		cfg.RedisCacheTTL = parsed
	}
	if value := strings.TrimSpace(os.Getenv("ALERT_DEDUP_TTL")); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("ALERT_DEDUP_TTL must be a positive duration")
		}
		cfg.AlertDedupTTL = parsed
	}
	if value := strings.TrimSpace(os.Getenv("REDIS_TLS_ENABLED")); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("REDIS_TLS_ENABLED must be true or false: %w", err)
		}
		cfg.RedisTLSEnabled = enabled
	}
	if value := strings.TrimSpace(os.Getenv("KAFKA_TLS_ENABLED")); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("KAFKA_TLS_ENABLED must be true or false: %w", err)
		}
		cfg.KafkaTLSEnabled = enabled
	}
	for name, target := range map[string]*int{
		"KAFKA_TOPIC_PARTITIONS":   &cfg.KafkaTopicPartitions,
		"KAFKA_REPLICATION_FACTOR": &cfg.KafkaReplicationFactor,
	} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 {
				return Config{}, fmt.Errorf("%s must be a positive integer", name)
			}
			*target = parsed
		}
	}
	for name, address := range map[string]string{
		"REST_BASE_URL": cfg.RESTBaseURL,
		"SOAP_ENDPOINT": cfg.SOAPEndpoint,
		"GRAPHQL_URL":   cfg.GraphQLURL,
	} {
		parsed, err := url.ParseRequestURI(address)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return Config{}, fmt.Errorf("%s must be an absolute HTTP or HTTPS URL", name)
		}
	}
	if strings.TrimSpace(cfg.MonitoringAddress) == "" || strings.TrimSpace(cfg.ListenAddress) == "" ||
		strings.TrimSpace(cfg.PostgresConfig) == "" || strings.TrimSpace(cfg.RedisAddress) == "" ||
		len(cfg.KafkaBrokers) == 0 || strings.TrimSpace(cfg.KafkaAlertsTopic) == "" ||
		strings.TrimSpace(cfg.KafkaEventsTopic) == "" || strings.TrimSpace(cfg.KafkaGroupID) == "" {
		return Config{}, fmt.Errorf("PORT, MONITORING_GRPC_ADDR, POSTGRES_CONFIG, Redis, and Kafka settings cannot be empty")
	}
	if err := validateProfile(profile); err != nil {
		return Config{}, fmt.Errorf("invalid demo vessel profile: %w", err)
	}
	return cfg, nil
}

func splitList(value string) []string {
	items := strings.Split(value, ",")
	result := make([]string, 0, len(items))
	for _, item := range items {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func envOrDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
