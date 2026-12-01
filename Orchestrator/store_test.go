package main

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestAlertDeduplicationUsesRedisTTL(t *testing.T) {
	server := miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := cache.Close(); err != nil {
			t.Errorf("close Redis client: %v", err)
		}
	})
	store := newWorkflowStore()
	store.redis = cache
	store.alertDedupTTL = time.Minute

	claimed, err := store.claimAlert(context.Background(), "alert-1")
	if err != nil || !claimed {
		t.Fatalf("first claim failed: claimed=%t err=%v", claimed, err)
	}
	claimed, err = store.claimAlert(context.Background(), "alert-1")
	if err != nil || claimed {
		t.Fatalf("duplicate alert was not rejected: claimed=%t err=%v", claimed, err)
	}
	server.FastForward(time.Minute)
	claimed, err = store.claimAlert(context.Background(), "alert-1")
	if err != nil || !claimed {
		t.Fatalf("expired alert fingerprint could not be claimed: claimed=%t err=%v", claimed, err)
	}
}

func TestWorkflowStateIsReadableFromRedisCache(t *testing.T) {
	server := miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := cache.Close(); err != nil {
			t.Errorf("close Redis client: %v", err)
		}
	})
	store := newWorkflowStore()
	store.redis = cache
	store.workflowCacheTTL = time.Minute

	workflow, created, err := store.start("alert-2", "workflow-2", "MSC-042")
	if err != nil || !created {
		t.Fatalf("workflow was not created: created=%t err=%v", created, err)
	}
	cached, ok, err := store.get(workflow.ID)
	if err != nil || !ok || cached.AssetID != "MSC-042" {
		t.Fatalf("workflow was not read from cache: workflow=%+v ok=%t err=%v", cached, ok, err)
	}
	workflows, err := store.list()
	if err != nil || len(workflows) != 1 || workflows[0].ID != workflow.ID {
		t.Fatalf("workflow index is incomplete: workflows=%+v err=%v", workflows, err)
	}
}

func TestVesselProfilesAreCachedInRedis(t *testing.T) {
	server := miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := cache.Close(); err != nil {
			t.Errorf("close Redis client: %v", err)
		}
	})
	store := newWorkflowStore()
	store.redis = cache
	store.workflowCacheTTL = time.Minute
	profile := testVesselProfile()
	if err := store.saveProfile(profile); err != nil {
		t.Fatal(err)
	}

	cached, ok, err := store.getProfile(context.Background(), profile.AssetID)
	if err != nil || !ok || cached.IMO != profile.IMO || len(cached.Containers) != 1 {
		t.Fatalf("vessel profile was not cached: profile=%+v ok=%t err=%v", cached, ok, err)
	}
}

func TestRecoverInterruptedWorkflowsMarksStaleWorkAsFailed(t *testing.T) {
	store := newWorkflowStore()
	workflow, created, err := store.start("alert-stale", "workflow-stale", "MSC-042")
	if err != nil || !created {
		t.Fatalf("workflow was not created: created=%t err=%v", created, err)
	}
	store.workflows[workflow.ID].UpdatedAt = time.Now().Add(-4 * time.Minute)

	if err := store.recoverInterruptedWorkflows(3 * time.Minute); err != nil {
		t.Fatal(err)
	}
	recovered, ok, err := store.get(workflow.ID)
	if err != nil || !ok || recovered.Status != "FAILED" ||
		recovered.Error != "workflow did not finish before its processing lease expired" {
		t.Fatalf("stale workflow was not recovered: workflow=%+v ok=%t err=%v", recovered, ok, err)
	}
}
