package upstream

import (
	"context"
	"log"
	"sort"
	"sync"
	"time"

	"portAnalytics/graph"
	monitoringv1 "portMonitoring/gen/monitoring/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// AlertFeed subscribes to Port-Monitoring's gRPC alert stream and keeps the latest
// alert per (asset, code) for a retention window, so repeated alerts such as a
// crane fault reported every few seconds appear once.
type AlertFeed struct {
	retention time.Duration
	mu        sync.Mutex
	latest    map[string]graph.MonitoringAlert
}

func NewAlertFeed(retention time.Duration) *AlertFeed {
	return &AlertFeed{retention: retention, latest: map[string]graph.MonitoringAlert{}}
}

// Run keeps a SubscribeAlerts stream open until ctx is cancelled, reconnecting on failure.
func (f *AlertFeed) Run(ctx context.Context, address string) {
	connection, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Printf("alert feed disabled: create gRPC client for %s: %v", address, err)
		return
	}
	defer connection.Close()
	client := monitoringv1.NewPortMonitoringClient(connection)
	backoff := time.Second
	for ctx.Err() == nil {
		stream, err := client.SubscribeAlerts(ctx, &monitoringv1.SubscribeAlertsRequest{})
		if err == nil {
			log.Printf("subscribed to Port-Monitoring alerts at %s", address)
			for {
				alert, recvErr := stream.Recv()
				if recvErr != nil {
					err = recvErr
					break
				}
				backoff = time.Second
				f.Add(alert)
			}
		}
		if ctx.Err() != nil {
			return
		}
		log.Printf("Port-Monitoring alert stream interrupted (retrying in %s): %v", backoff, err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 15*time.Second {
			backoff *= 2
		}
	}
}

func (f *AlertFeed) Add(alert *monitoringv1.OperationalAlert) {
	if alert == nil || alert.Id == "" {
		return
	}
	detected := time.Now().UTC()
	if alert.DetectedAt != nil && alert.DetectedAt.CheckValid() == nil {
		detected = alert.DetectedAt.AsTime().UTC()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.latest[alert.AssetId+"|"+alert.Code] = graph.MonitoringAlert{
		ID:         alert.Id,
		AssetID:    alert.AssetId,
		Severity:   alert.Severity,
		Code:       alert.Code,
		Message:    alert.Message,
		DetectedAt: detected,
	}
}

// RecentAlerts returns alerts still within the retention window, newest first.
func (f *AlertFeed) RecentAlerts() []graph.MonitoringAlert {
	cutoff := time.Now().Add(-f.retention)
	f.mu.Lock()
	defer f.mu.Unlock()
	result := make([]graph.MonitoringAlert, 0, len(f.latest))
	for key, alert := range f.latest {
		if alert.DetectedAt.Before(cutoff) {
			delete(f.latest, key)
			continue
		}
		result = append(result, alert)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].DetectedAt.After(result[j].DetectedAt) })
	return result
}
