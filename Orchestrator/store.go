package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type workflowStore struct {
	mu               sync.RWMutex
	workflows        map[string]*Workflow
	order            []string
	alerts           map[string]string
	nextSubID        uint64
	subscribers      map[uint64]chan Workflow
	db               *gorm.DB
	redis            *redis.Client
	workflowCacheTTL time.Duration
	alertDedupTTL    time.Duration
	profiles         map[string]VesselProfile
}

type workflowRecord struct {
	ID        string    `gorm:"primaryKey"`
	AlertID   string    `gorm:"uniqueIndex"`
	AssetID   string    `gorm:"index"`
	Snapshot  []byte    `gorm:"type:jsonb;not null"`
	CreatedAt time.Time `gorm:"index"`
	UpdatedAt time.Time
}

type profileRecord struct {
	AssetID  string `gorm:"primaryKey"`
	Snapshot []byte `gorm:"type:jsonb;not null"`
}

type workflowOutboxRecord struct {
	ID          string     `gorm:"primaryKey"`
	WorkflowID  string     `gorm:"index"`
	Payload     []byte     `gorm:"type:jsonb;not null"`
	CreatedAt   time.Time  `gorm:"index"`
	PublishedAt *time.Time `gorm:"index"`
}

type workflowLifecycleEvent struct {
	EventID   string    `json:"eventId"`
	AlertID   string    `json:"alertId"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"createdAt"`
	Workflow  Workflow  `json:"workflow"`
}

func newWorkflowStore() *workflowStore {
	return &workflowStore{
		workflows:   make(map[string]*Workflow),
		alerts:      make(map[string]string),
		subscribers: make(map[uint64]chan Workflow),
		profiles:    make(map[string]VesselProfile),
	}
}

func newPersistentWorkflowStore(
	db *gorm.DB,
	cache *redis.Client,
	workflowCacheTTL time.Duration,
	alertDedupTTL time.Duration,
) (*workflowStore, error) {
	store := newWorkflowStore()
	store.db = db
	store.redis = cache
	store.workflowCacheTTL = workflowCacheTTL
	store.alertDedupTTL = alertDedupTTL
	if err := db.AutoMigrate(&workflowRecord{}, &profileRecord{}, &workflowOutboxRecord{}); err != nil {
		return nil, fmt.Errorf("migrate orchestrator state tables: %w", err)
	}

	var workflowRows []workflowRecord
	if err := db.Order("created_at ASC").Find(&workflowRows).Error; err != nil {
		return nil, fmt.Errorf("load persisted workflows: %w", err)
	}
	for _, row := range workflowRows {
		var workflow Workflow
		if err := json.Unmarshal(row.Snapshot, &workflow); err != nil {
			return nil, fmt.Errorf("decode persisted workflow %s: %w", row.ID, err)
		}
		workflow.AlertID = row.AlertID
		store.workflows[workflow.ID] = &workflow
		store.order = append(store.order, workflow.ID)
		store.alerts[workflow.AlertID] = workflow.ID
	}
	if err := store.recoverInterruptedWorkflows(3 * time.Minute); err != nil {
		return nil, err
	}

	var profileRows []profileRecord
	if err := db.Find(&profileRows).Error; err != nil {
		return nil, fmt.Errorf("load persisted vessel profiles: %w", err)
	}
	for _, row := range profileRows {
		var profile VesselProfile
		if err := json.Unmarshal(row.Snapshot, &profile); err != nil {
			return nil, fmt.Errorf("decode persisted vessel profile %s: %w", row.AssetID, err)
		}
		store.profiles[row.AssetID] = cloneProfile(profile)
	}
	return store, nil
}

func (s *workflowStore) recoverInterruptedWorkflows(staleAfter time.Duration) error {
	cutoff := time.Now().UTC().Add(-staleAfter)
	if s.db != nil {
		var rows []workflowRecord
		if err := s.db.Where("updated_at < ? AND snapshot->>'status' = ?", cutoff, "RUNNING").
			Find(&rows).Error; err != nil {
			return fmt.Errorf("load stale workflows: %w", err)
		}
		for _, row := range rows {
			workflow, err := decodeWorkflow(row)
			if err != nil {
				return err
			}
			if workflow.Status != "RUNNING" {
				continue
			}
			workflow.Status = "FAILED"
			workflow.Stage = "Workflow failed"
			workflow.Error = "workflow did not finish before its processing lease expired"
			workflow.UpdatedAt = time.Now().UTC()
			workflow.Events = append(workflow.Events, WorkflowEvent{
				At:      workflow.UpdatedAt,
				Stage:   workflow.Stage,
				Status:  "FAILED",
				Message: workflow.Error,
			})
			recovered, err := s.persistWorkflowIfUnchanged(row.UpdatedAt, workflow)
			if err != nil {
				return fmt.Errorf("mark interrupted workflow %s failed: %w", workflow.ID, err)
			}
			if !recovered {
				continue
			}
			log.Printf("marked interrupted workflow %s as failed", workflow.ID)
			s.mu.Lock()
			s.addWorkflowLocked(workflow)
			s.mu.Unlock()
			s.cacheWorkflow(workflow)
		}
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, workflow := range s.workflows {
		if workflow.Status != "RUNNING" || !workflow.UpdatedAt.Before(cutoff) {
			continue
		}
		previous := cloneWorkflow(*workflow)
		workflow.Status = "FAILED"
		workflow.Stage = "Workflow failed"
		workflow.Error = "workflow did not finish before its processing lease expired"
		workflow.UpdatedAt = time.Now().UTC()
		workflow.Events = append(workflow.Events, WorkflowEvent{
			At:      workflow.UpdatedAt,
			Stage:   workflow.Stage,
			Status:  "FAILED",
			Message: workflow.Error,
		})
		if err := s.persistWorkflow(*workflow, false); err != nil {
			*workflow = previous
			return fmt.Errorf("mark interrupted workflow %s failed: %w", workflow.ID, err)
		}
		log.Printf("marked interrupted workflow %s as failed", workflow.ID)
		s.cacheWorkflow(*workflow)
	}
	return nil
}

func (s *workflowStore) saveProfile(profile VesselProfile) error {
	snapshot, err := json.Marshal(profile)
	if err != nil {
		return fmt.Errorf("encode vessel profile: %w", err)
	}
	if s.db != nil {
		if err := s.db.Save(&profileRecord{AssetID: profile.AssetID, Snapshot: snapshot}).Error; err != nil {
			return fmt.Errorf("persist vessel profile %s: %w", profile.AssetID, err)
		}
	}
	s.mu.Lock()
	s.profiles[profile.AssetID] = cloneProfile(profile)
	s.mu.Unlock()
	s.cacheProfile(profile)
	return nil
}

func (s *workflowStore) getProfile(ctx context.Context, assetID string) (VesselProfile, bool, error) {
	if s.redis != nil {
		cacheCtx, cancel := context.WithTimeout(ctx, time.Second)
		cached, err := s.redis.Get(cacheCtx, profileCacheKey(assetID)).Bytes()
		cancel()
		if err == nil {
			var profile VesselProfile
			if err := json.Unmarshal(cached, &profile); err == nil {
				return cloneProfile(profile), true, nil
			}
			log.Printf("decode Redis vessel profile cache for %s", assetID)
		} else if err != redis.Nil {
			log.Printf("read Redis vessel profile cache for %s: %v", assetID, err)
		}
	}
	if s.db != nil {
		var row profileRecord
		if err := s.db.WithContext(ctx).Where("asset_id = ?", assetID).First(&row).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return VesselProfile{}, false, nil
			}
			return VesselProfile{}, false, fmt.Errorf("load persisted vessel profile %s: %w", assetID, err)
		}
		var profile VesselProfile
		if err := json.Unmarshal(row.Snapshot, &profile); err != nil {
			return VesselProfile{}, false, fmt.Errorf("decode persisted vessel profile %s: %w", assetID, err)
		}
		s.cacheProfile(profile)
		return cloneProfile(profile), true, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	profile, ok := s.profiles[assetID]
	if !ok {
		return VesselProfile{}, false, nil
	}
	return cloneProfile(profile), true, nil
}

func (s *workflowStore) claimAlert(ctx context.Context, alertID string) (bool, error) {
	if s.redis == nil {
		return true, nil
	}
	claimed, err := s.redis.SetNX(ctx, "orchestrator:alert:"+alertID, "1", s.alertDedupTTL).Result()
	if err != nil {
		return false, fmt.Errorf("claim alert deduplication key: %w", err)
	}
	return claimed, nil
}

func (s *workflowStore) releaseAlert(ctx context.Context, alertID string) error {
	if s.redis == nil {
		return nil
	}
	if err := s.redis.Del(ctx, "orchestrator:alert:"+alertID).Err(); err != nil {
		return fmt.Errorf("release alert deduplication key: %w", err)
	}
	return nil
}

func (s *workflowStore) alertIsTerminal(ctx context.Context, alertID string) (bool, error) {
	if s.db != nil {
		var row workflowRecord
		if err := s.db.WithContext(ctx).Select("snapshot").
			Where("alert_id = ?", alertID).First(&row).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return false, nil
			}
			return false, fmt.Errorf("load workflow for alert %s: %w", alertID, err)
		}
		var workflow Workflow
		if err := json.Unmarshal(row.Snapshot, &workflow); err != nil {
			return false, fmt.Errorf("decode workflow for alert %s: %w", alertID, err)
		}
		return workflow.Status == "COMPLETED" || workflow.Status == "FAILED", nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.alerts[alertID]
	if !ok || s.workflows[id] == nil {
		return false, nil
	}
	status := s.workflows[id].Status
	return status == "COMPLETED" || status == "FAILED", nil
}

func (s *workflowStore) start(alertID, workflowID, assetID string) (Workflow, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existingID, seen := s.alerts[alertID]; seen {
		return cloneWorkflow(*s.workflows[existingID]), false, nil
	}
	if s.db != nil {
		var existing workflowRecord
		err := s.db.Where("alert_id = ?", alertID).First(&existing).Error
		if err == nil {
			workflow, decodeErr := decodeWorkflow(existing)
			if decodeErr != nil {
				return Workflow{}, false, decodeErr
			}
			s.addWorkflowLocked(workflow)
			s.cacheWorkflow(workflow)
			return cloneWorkflow(workflow), false, nil
		}
		if err != gorm.ErrRecordNotFound {
			return Workflow{}, false, fmt.Errorf("check persisted alert %s: %w", alertID, err)
		}
	}

	now := time.Now().UTC()
	workflow := Workflow{
		ID:              workflowID,
		AlertID:         alertID,
		AssetID:         assetID,
		Status:          "RUNNING",
		Stage:           "Vessel detected",
		CustomsStatus:   "PENDING",
		ClearanceStatus: "PENDING",
		Containers:      []ContainerProgress{},
		Events: []WorkflowEvent{{
			At:      now,
			Stage:   "Vessel detected",
			Status:  "COMPLETED",
			Message: "AIS telemetry entered the configured port arrival zone",
		}},
		UpdatedAt: now,
	}
	if err := s.persistWorkflow(workflow, true); err != nil {
		if s.db != nil {
			var existing workflowRecord
			if queryErr := s.db.Where("alert_id = ?", alertID).First(&existing).Error; queryErr == nil {
				existingWorkflow, decodeErr := decodeWorkflow(existing)
				if decodeErr != nil {
					return Workflow{}, false, decodeErr
				}
				s.addWorkflowLocked(existingWorkflow)
				return cloneWorkflow(existingWorkflow), false, nil
			}
		}
		return Workflow{}, false, err
	}
	s.addWorkflowLocked(workflow)
	s.cacheWorkflow(workflow)
	s.publishLocked(workflow)
	return cloneWorkflow(workflow), true, nil
}

func (s *workflowStore) update(id string, update func(*Workflow)) (Workflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	workflow := s.workflows[id]
	if workflow == nil {
		return Workflow{}, fmt.Errorf("workflow %s is not loaded", id)
	}
	previous := cloneWorkflow(*workflow)
	update(workflow)
	workflow.UpdatedAt = time.Now().UTC()
	if err := s.persistWorkflow(*workflow, false); err != nil {
		*workflow = previous
		return cloneWorkflow(previous), err
	}
	s.cacheWorkflow(*workflow)
	snapshot := cloneWorkflow(*workflow)
	s.publishLocked(snapshot)
	return snapshot, nil
}

func (s *workflowStore) get(id string) (Workflow, bool, error) {
	if s.redis != nil {
		cached, err := s.redis.Get(context.Background(), workflowCacheKey(id)).Bytes()
		if err == nil {
			var workflow Workflow
			if err := json.Unmarshal(cached, &workflow); err == nil {
				s.mu.Lock()
				s.workflows[id] = ptrWorkflow(workflow)
				s.mu.Unlock()
				return cloneWorkflow(workflow), true, nil
			}
			log.Printf("decode Redis workflow cache for %s", id)
		} else if err != redis.Nil {
			log.Printf("read Redis workflow cache for %s: %v", id, err)
		}
	}
	if s.db != nil {
		var row workflowRecord
		if err := s.db.Where("id = ?", id).First(&row).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return Workflow{}, false, nil
			}
			return Workflow{}, false, fmt.Errorf("load workflow %s: %w", id, err)
		}
		workflow, err := decodeWorkflow(row)
		if err != nil {
			return Workflow{}, false, err
		}
		s.mu.Lock()
		s.workflows[id] = ptrWorkflow(workflow)
		s.mu.Unlock()
		s.cacheWorkflow(workflow)
		return cloneWorkflow(workflow), true, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	workflow, ok := s.workflows[id]
	if !ok {
		return Workflow{}, false, nil
	}
	return cloneWorkflow(*workflow), true, nil
}

func (s *workflowStore) list() ([]Workflow, error) {
	if s.db == nil && s.redis != nil {
		ids, err := s.redis.ZRevRange(context.Background(), workflowCacheIndex, 0, -1).Result()
		if err != nil && err != redis.Nil {
			log.Printf("read Redis workflow index: %v", err)
		} else if len(ids) > 0 {
			workflows := make([]Workflow, 0, len(ids))
			cacheComplete := true
			for _, id := range ids {
				cached, err := s.redis.Get(context.Background(), workflowCacheKey(id)).Bytes()
				if err != nil {
					cacheComplete = false
					break
				}
				var workflow Workflow
				if err := json.Unmarshal(cached, &workflow); err != nil {
					log.Printf("decode Redis workflow cache for %s", id)
					cacheComplete = false
					break
				}
				workflows = append(workflows, workflow)
			}
			if cacheComplete {
				return workflows, nil
			}
		}
	}
	if s.db != nil {
		var rows []workflowRecord
		if err := s.db.Order("created_at DESC").Find(&rows).Error; err != nil {
			return nil, fmt.Errorf("list persisted workflows: %w", err)
		}
		workflows := make([]Workflow, 0, len(rows))
		for _, row := range rows {
			workflow, err := decodeWorkflow(row)
			if err != nil {
				return nil, err
			}
			workflows = append(workflows, workflow)
			s.cacheWorkflow(workflow)
		}
		return workflows, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	workflows := make([]Workflow, 0, len(s.order))
	for index := len(s.order) - 1; index >= 0; index-- {
		if workflow := s.workflows[s.order[index]]; workflow != nil {
			workflows = append(workflows, cloneWorkflow(*workflow))
		}
	}
	return workflows, nil
}

func (s *workflowStore) subscribe() (uint64, <-chan Workflow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextSubID++
	events := make(chan Workflow, 16)
	s.subscribers[s.nextSubID] = events
	return s.nextSubID, events
}

func (s *workflowStore) unsubscribe(id uint64) {
	s.mu.Lock()
	delete(s.subscribers, id)
	s.mu.Unlock()
}

func (s *workflowStore) publishLocked(workflow Workflow) {
	for _, subscriber := range s.subscribers {
		select {
		case subscriber <- cloneWorkflow(workflow):
		default:
			select {
			case <-subscriber:
			default:
			}
			select {
			case subscriber <- cloneWorkflow(workflow):
			default:
			}
		}
	}
}

func (s *workflowStore) persistWorkflow(workflow Workflow, create bool) error {
	if s.db == nil {
		return nil
	}
	snapshot, err := json.Marshal(workflow)
	if err != nil {
		return fmt.Errorf("encode workflow %s: %w", workflow.ID, err)
	}
	event := workflowLifecycleEvent{
		EventID:   uuid.NewString(),
		AlertID:   workflow.AlertID,
		Type:      lifecycleEventType(workflow),
		CreatedAt: workflow.UpdatedAt,
		Workflow:  cloneWorkflow(workflow),
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode lifecycle event for workflow %s: %w", workflow.ID, err)
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		record := workflowRecord{
			ID:        workflow.ID,
			AlertID:   workflow.AlertID,
			AssetID:   workflow.AssetID,
			Snapshot:  snapshot,
			UpdatedAt: workflow.UpdatedAt,
		}
		if create {
			record.CreatedAt = workflow.UpdatedAt
			if err := tx.Create(&record).Error; err != nil {
				return fmt.Errorf("insert workflow %s: %w", workflow.ID, err)
			}
		} else {
			result := tx.Model(&workflowRecord{}).
				Where("id = ?", workflow.ID).
				Updates(map[string]any{
					"alert_id":   workflow.AlertID,
					"asset_id":   workflow.AssetID,
					"snapshot":   snapshot,
					"updated_at": workflow.UpdatedAt,
				})
			if result.Error != nil {
				return fmt.Errorf("update workflow %s: %w", workflow.ID, result.Error)
			}
			if result.RowsAffected == 0 {
				return fmt.Errorf("update workflow %s: record not found", workflow.ID)
			}
		}
		if err := tx.Create(&workflowOutboxRecord{
			ID:         event.EventID,
			WorkflowID: workflow.ID,
			Payload:    payload,
			CreatedAt:  event.CreatedAt,
		}).Error; err != nil {
			return fmt.Errorf("insert workflow event outbox record: %w", err)
		}
		return nil
	})
}

func (s *workflowStore) persistWorkflowIfUnchanged(expectedUpdatedAt time.Time, workflow Workflow) (bool, error) {
	snapshot, err := json.Marshal(workflow)
	if err != nil {
		return false, fmt.Errorf("encode workflow %s: %w", workflow.ID, err)
	}
	event := workflowLifecycleEvent{
		EventID:   uuid.NewString(),
		AlertID:   workflow.AlertID,
		Type:      lifecycleEventType(workflow),
		CreatedAt: workflow.UpdatedAt,
		Workflow:  cloneWorkflow(workflow),
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return false, fmt.Errorf("encode lifecycle event for workflow %s: %w", workflow.ID, err)
	}
	updated := false
	err = s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&workflowRecord{}).
			Where("id = ? AND updated_at = ?", workflow.ID, expectedUpdatedAt).
			Updates(map[string]any{
				"snapshot":   snapshot,
				"updated_at": workflow.UpdatedAt,
			})
		if result.Error != nil {
			return fmt.Errorf("update stale workflow %s: %w", workflow.ID, result.Error)
		}
		if result.RowsAffected == 0 {
			return nil
		}
		if err := tx.Create(&workflowOutboxRecord{
			ID:         event.EventID,
			WorkflowID: workflow.ID,
			Payload:    payload,
			CreatedAt:  event.CreatedAt,
		}).Error; err != nil {
			return fmt.Errorf("insert workflow event outbox record: %w", err)
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return updated, nil
}

func lifecycleEventType(workflow Workflow) string {
	switch workflow.Status {
	case "COMPLETED":
		return "workflow.completed"
	case "FAILED":
		return "workflow.failed"
	default:
		if len(workflow.Events) == 1 {
			return "workflow.started"
		}
		return "workflow.updated"
	}
}

func (s *workflowStore) publishPendingEvents(ctx context.Context, writer *kafka.Writer) error {
	if s.db == nil {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var pending []workflowOutboxRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("published_at IS NULL").
			Order("created_at ASC").
			Limit(50).
			Find(&pending).Error; err != nil {
			return fmt.Errorf("load pending workflow events: %w", err)
		}
		for _, event := range pending {
			if err := writer.WriteMessages(ctx, kafka.Message{
				Key:   []byte(event.WorkflowID),
				Value: event.Payload,
				Time:  event.CreatedAt,
			}); err != nil {
				return fmt.Errorf("publish workflow event %s: %w", event.ID, err)
			}
			now := time.Now().UTC()
			if err := tx.Model(&workflowOutboxRecord{}).
				Where("id = ?", event.ID).
				Update("published_at", now).Error; err != nil {
				return fmt.Errorf("mark workflow event %s published: %w", event.ID, err)
			}
		}
		return nil
	})
}

func (s *workflowStore) cacheWorkflow(workflow Workflow) {
	if s.redis == nil {
		return
	}
	payload, err := json.Marshal(workflow)
	if err != nil {
		log.Printf("encode workflow %s for Redis cache: %v", workflow.ID, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.redis.Set(ctx, workflowCacheKey(workflow.ID), payload, s.workflowCacheTTL).Err(); err != nil {
		log.Printf("cache workflow %s in Redis: %v", workflow.ID, err)
	}
	if s.db != nil {
		return
	}
	createdAt := workflow.UpdatedAt
	if len(workflow.Events) > 0 {
		createdAt = workflow.Events[0].At
	}
	if err := s.redis.ZAdd(ctx, workflowCacheIndex, redis.Z{
		Score:  float64(createdAt.UnixMicro()),
		Member: workflow.ID,
	}).Err(); err != nil {
		log.Printf("index workflow %s in Redis: %v", workflow.ID, err)
	}
}

func (s *workflowStore) cacheProfile(profile VesselProfile) {
	if s.redis == nil {
		return
	}
	payload, err := json.Marshal(profile)
	if err != nil {
		log.Printf("encode vessel profile %s for Redis cache: %v", profile.AssetID, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.redis.Set(ctx, profileCacheKey(profile.AssetID), payload, s.workflowCacheTTL).Err(); err != nil {
		log.Printf("cache vessel profile %s in Redis: %v", profile.AssetID, err)
	}
}

const workflowCacheIndex = "orchestrator:workflows:index"

func workflowCacheKey(id string) string {
	return "orchestrator:workflow:" + id
}

func profileCacheKey(assetID string) string {
	return "orchestrator:profile:" + assetID
}

func (s *workflowStore) addWorkflowLocked(workflow Workflow) {
	if s.workflows[workflow.ID] == nil {
		s.order = append(s.order, workflow.ID)
	}
	s.workflows[workflow.ID] = ptrWorkflow(workflow)
	s.alerts[workflow.AlertID] = workflow.ID
}

func decodeWorkflow(record workflowRecord) (Workflow, error) {
	var workflow Workflow
	if err := json.Unmarshal(record.Snapshot, &workflow); err != nil {
		return Workflow{}, fmt.Errorf("decode persisted workflow %s: %w", record.ID, err)
	}
	workflow.AlertID = record.AlertID
	return workflow, nil
}

func ptrWorkflow(workflow Workflow) *Workflow {
	copy := cloneWorkflow(workflow)
	return &copy
}

func cloneWorkflow(workflow Workflow) Workflow {
	workflow.Containers = append([]ContainerProgress(nil), workflow.Containers...)
	workflow.Events = append([]WorkflowEvent(nil), workflow.Events...)
	return workflow
}
