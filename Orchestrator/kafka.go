package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"strconv"
	"time"

	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"github.com/segmentio/kafka-go"
	"google.golang.org/protobuf/encoding/protojson"
)

func newAlertReader(config Config) *kafka.Reader {
	var tlsConfig *tls.Config
	if config.KafkaTLSEnabled {
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return kafka.NewReader(kafka.ReaderConfig{
		Brokers:               config.KafkaBrokers,
		Topic:                 config.KafkaAlertsTopic,
		GroupID:               config.KafkaGroupID,
		MinBytes:              1,
		MaxBytes:              10e6,
		WatchPartitionChanges: true,
		Dialer: &kafka.Dialer{
			Timeout: 10 * time.Second,
			TLS:     tlsConfig,
		},
	})
}

func newWorkflowEventWriter(config Config) *kafka.Writer {
	writer := &kafka.Writer{
		Addr:                   kafka.TCP(config.KafkaBrokers...),
		Topic:                  config.KafkaEventsTopic,
		Balancer:               &kafka.Hash{},
		RequiredAcks:           kafka.RequireAll,
		AllowAutoTopicCreation: true,
	}
	// Only set Transport when TLS is enabled: a nil *kafka.Transport stored in the
	// RoundTripper interface is not a nil interface and panics on first write.
	if config.KafkaTLSEnabled {
		writer.Transport = &kafka.Transport{TLS: &tls.Config{MinVersion: tls.VersionTLS12}}
	}
	return writer
}

// ensureKafkaTopics creates the alert and workflow-event topics if they do not exist yet.
// A consumer group that joins before its topic exists is assigned no partitions and
// never receives messages, so this must run before the alert reader starts.
func ensureKafkaTopics(ctx context.Context, config Config) error {
	dialer := &kafka.Dialer{Timeout: 10 * time.Second, TLS: kafkaTLSConfig(config.KafkaTLSEnabled)}
	connection, err := dialer.DialContext(ctx, "tcp", config.KafkaBrokers[0])
	if err != nil {
		return fmt.Errorf("connect to Kafka: %w", err)
	}
	defer connection.Close()
	controller, err := connection.Controller()
	if err != nil {
		return fmt.Errorf("find Kafka controller: %w", err)
	}
	controllerConnection, err := dialer.DialContext(ctx, "tcp",
		net.JoinHostPort(controller.Host, strconv.Itoa(controller.Port)))
	if err != nil {
		return fmt.Errorf("connect to Kafka controller: %w", err)
	}
	defer controllerConnection.Close()
	topics := make([]kafka.TopicConfig, 0, 2)
	for _, topic := range []string{config.KafkaAlertsTopic, config.KafkaEventsTopic} {
		topics = append(topics, kafka.TopicConfig{
			Topic:             topic,
			NumPartitions:     config.KafkaTopicPartitions,
			ReplicationFactor: config.KafkaReplicationFactor,
		})
	}
	// CreateTopics ignores topics that already exist.
	if err := controllerConnection.CreateTopics(topics...); err != nil {
		return fmt.Errorf("create Kafka topics: %w", err)
	}
	return nil
}

func (e *WorkflowEngine) ConsumeAlerts(ctx context.Context, reader *kafka.Reader, brokers []string, tlsEnabled bool) {
	defer e.ready.Store(false)
	dialer := &kafka.Dialer{
		Timeout: 10 * time.Second,
		TLS:     kafkaTLSConfig(tlsEnabled),
	}
	backoff := time.Second
	for ctx.Err() == nil {
		if !checkKafkaConnection(ctx, dialer, brokers) {
			e.ready.Store(false)
			if !waitForKafkaRetry(ctx, backoff) {
				return
			}
			if backoff < 10*time.Second {
				backoff *= 2
			}
			continue
		}
		e.ready.Store(true)
		backoff = time.Second
		message, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			e.ready.Store(false)
			log.Printf("read monitoring alert from Kafka: %v", err)
			if !waitForKafkaRetry(ctx, backoff) {
				return
			}
			continue
		}

		var alert monitoringv1.OperationalAlert
		if err := protojson.Unmarshal(message.Value, &alert); err != nil {
			log.Printf("decode Kafka monitoring alert at offset %d: %v", message.Offset, err)
			if !commitKafkaMessage(ctx, reader, message) {
				return
			}
			continue
		}
		if alert.Code == arrivalAlertCode {
			if alert.Id == "" || alert.AssetId == "" {
				log.Printf("discard invalid vessel-arrival alert at offset %d: missing alert or asset ID", message.Offset)
				if !commitKafkaMessage(ctx, reader, message) {
					return
				}
				continue
			}
			handleErr := e.HandleArrival(ctx, &alert)
			terminal, terminalErr := e.store.alertIsTerminal(ctx, alert.Id)
			if terminalErr != nil {
				log.Printf("check workflow completion for alert %s: %v", alert.Id, terminalErr)
				if !waitForKafkaRetry(ctx, time.Second) {
					return
				}
				continue
			}
			if !terminal {
				if err := e.store.recoverInterruptedWorkflows(3 * time.Minute); err != nil {
					log.Printf("recover interrupted workflows after alert %s: %v", alert.Id, err)
				} else {
					terminal, terminalErr = e.store.alertIsTerminal(ctx, alert.Id)
					if terminalErr != nil {
						log.Printf("recheck workflow completion for alert %s: %v", alert.Id, terminalErr)
						if !waitForKafkaRetry(ctx, time.Second) {
							return
						}
						continue
					}
				}
			}
			if !terminal {
				if handleErr != nil {
					log.Printf("process vessel-arrival workflow for %s: %v", alert.AssetId, handleErr)
				}
				if !waitForKafkaRetry(ctx, time.Second) {
					return
				}
				continue
			}
			if handleErr != nil {
				log.Printf("vessel-arrival workflow for %s failed: %v", alert.AssetId, handleErr)
			}
		}
		if !commitKafkaMessage(ctx, reader, message) {
			return
		}
	}
}

func (e *WorkflowEngine) PublishWorkflowEvents(ctx context.Context, writer *kafka.Writer) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		publishCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := e.store.publishPendingEvents(publishCtx, writer)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("publish workflow lifecycle events: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func checkKafkaConnection(ctx context.Context, dialer *kafka.Dialer, brokers []string) bool {
	if len(brokers) == 0 {
		log.Printf("Kafka broker list is empty")
		return false
	}
	connection, err := dialer.DialContext(ctx, "tcp", brokers[0])
	if err != nil {
		log.Printf("connect to Kafka broker %s: %v", brokers[0], err)
		return false
	}
	if err := connection.Close(); err != nil {
		log.Printf("close Kafka broker connection: %v", err)
	}
	return true
}

func kafkaTLSConfig(enabled bool) *tls.Config {
	if !enabled {
		return nil
	}
	return &tls.Config{MinVersion: tls.VersionTLS12}
}

func waitForKafkaRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func commitKafkaMessage(ctx context.Context, reader *kafka.Reader, message kafka.Message) bool {
	for ctx.Err() == nil {
		if err := reader.CommitMessages(ctx, message); err == nil {
			return true
		} else {
			log.Printf("commit Kafka message at offset %d: %v", message.Offset, err)
		}
		if !waitForKafkaRetry(ctx, time.Second) {
			return false
		}
	}
	return false
}
