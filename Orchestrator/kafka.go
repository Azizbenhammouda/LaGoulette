package main

import (
	"context"
	"crypto/tls"
	"log"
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
		Brokers:  config.KafkaBrokers,
		Topic:    config.KafkaAlertsTopic,
		GroupID:  config.KafkaGroupID,
		MinBytes: 1,
		MaxBytes: 10e6,
		Dialer: &kafka.Dialer{
			Timeout: 10 * time.Second,
			TLS:     tlsConfig,
		},
	})
}

func newWorkflowEventWriter(config Config) *kafka.Writer {
	var transport *kafka.Transport
	if config.KafkaTLSEnabled {
		transport = &kafka.Transport{TLS: &tls.Config{MinVersion: tls.VersionTLS12}}
	}
	return &kafka.Writer{
		Addr:                   kafka.TCP(config.KafkaBrokers...),
		Topic:                  config.KafkaEventsTopic,
		Balancer:               &kafka.Hash{},
		RequiredAcks:           kafka.RequireAll,
		AllowAutoTopicCreation: true,
		Transport:              transport,
	}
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
