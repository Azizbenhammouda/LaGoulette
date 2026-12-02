package monitoring

import (
	"context"
	"crypto/tls"
	"fmt"
	"strings"
	"time"

	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"github.com/segmentio/kafka-go"
	"google.golang.org/protobuf/encoding/protojson"
)

type KafkaAlertPublisher struct {
	writer *kafka.Writer
}

func NewKafkaAlertPublisher(brokers []string, topic string, tlsEnabled bool) (*KafkaAlertPublisher, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("at least one Kafka broker is required")
	}
	if strings.TrimSpace(topic) == "" {
		return nil, fmt.Errorf("Kafka alert topic is required")
	}
	writer := &kafka.Writer{
		Addr:                   kafka.TCP(brokers...),
		Topic:                  topic,
		Balancer:               &kafka.Hash{},
		RequiredAcks:           kafka.RequireAll,
		AllowAutoTopicCreation: true,
	}
	// Only set Transport when TLS is enabled: assigning a nil *kafka.Transport to the
	// RoundTripper interface yields a non-nil interface and panics on first write.
	if tlsConfig := kafkaTLSConfig(tlsEnabled); tlsConfig != nil {
		writer.Transport = &kafka.Transport{TLS: tlsConfig}
	}
	return &KafkaAlertPublisher{writer: writer}, nil
}

func (p *KafkaAlertPublisher) PublishAlert(ctx context.Context, alert *monitoringv1.OperationalAlert) error {
	payload, err := protojson.Marshal(alert)
	if err != nil {
		return fmt.Errorf("encode operational alert: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := p.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(alert.Id),
		Value: payload,
		Time:  time.Now().UTC(),
	}); err != nil {
		return fmt.Errorf("write operational alert to Kafka: %w", err)
	}
	return nil
}

func (p *KafkaAlertPublisher) Close() error {
	if err := p.writer.Close(); err != nil {
		return fmt.Errorf("close Kafka alert publisher: %w", err)
	}
	return nil
}

func kafkaTLSConfig(enabled bool) *tls.Config {
	if !enabled {
		return nil
	}
	return &tls.Config{MinVersion: tls.VersionTLS12}
}
