package main

import (
	"reflect"
	"testing"
	"time"
)

func TestLoadConfigParsesKafkaAndRedisSettings(t *testing.T) {
	t.Setenv("POSTGRES_CONFIG", "host=localhost")
	t.Setenv("KAFKA_BROKERS", "broker-a:9092, broker-b:9092,,")
	t.Setenv("REDIS_CACHE_TTL", "2m")
	t.Setenv("ALERT_DEDUP_TTL", "48h")
	t.Setenv("REDIS_TLS_ENABLED", "true")
	t.Setenv("KAFKA_TLS_ENABLED", "true")

	config, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(config.KafkaBrokers, []string{"broker-a:9092", "broker-b:9092"}) ||
		config.RedisCacheTTL != 2*time.Minute || config.AlertDedupTTL != 48*time.Hour ||
		!config.RedisTLSEnabled || !config.KafkaTLSEnabled {
		t.Fatalf("unexpected Kafka/Redis configuration: %+v", config)
	}
}

func TestLoadConfigRejectsNonPositiveRedisCacheTTL(t *testing.T) {
	t.Setenv("POSTGRES_CONFIG", "host=localhost")
	t.Setenv("REDIS_CACHE_TTL", "0s")
	if _, err := loadConfig(); err == nil {
		t.Fatal("expected a non-positive Redis cache TTL to be rejected")
	}
}
