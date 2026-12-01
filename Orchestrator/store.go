package main

import (
	"sync"
	"time"
)

type workflowStore struct {
	mu          sync.RWMutex
	workflows   map[string]*Workflow
	order       []string
	alerts      map[string]string
	nextSubID   uint64
	subscribers map[uint64]chan Workflow
}

func newWorkflowStore() *workflowStore {
	return &workflowStore{
		workflows:   make(map[string]*Workflow),
		alerts:      make(map[string]string),
		subscribers: make(map[uint64]chan Workflow),
	}
}

func (s *workflowStore) start(alertID, workflowID, assetID string) (Workflow, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existingID, seen := s.alerts[alertID]; seen {
		return cloneWorkflow(*s.workflows[existingID]), false
	}
	now := time.Now().UTC()
	workflow := &Workflow{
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
	s.workflows[workflowID] = workflow
	s.order = append(s.order, workflowID)
	s.alerts[alertID] = workflowID
	s.publishLocked(*workflow)
	return cloneWorkflow(*workflow), true
}

func (s *workflowStore) update(id string, update func(*Workflow)) Workflow {
	s.mu.Lock()
	defer s.mu.Unlock()
	workflow := s.workflows[id]
	update(workflow)
	workflow.UpdatedAt = time.Now().UTC()
	snapshot := cloneWorkflow(*workflow)
	s.publishLocked(snapshot)
	return snapshot
}

func (s *workflowStore) get(id string) (Workflow, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	workflow, ok := s.workflows[id]
	if !ok {
		return Workflow{}, false
	}
	return cloneWorkflow(*workflow), true
}

func (s *workflowStore) list() []Workflow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	workflows := make([]Workflow, 0, len(s.order))
	for index := len(s.order) - 1; index >= 0; index-- {
		if workflow := s.workflows[s.order[index]]; workflow != nil {
			workflows = append(workflows, cloneWorkflow(*workflow))
		}
	}
	return workflows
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

func cloneWorkflow(workflow Workflow) Workflow {
	workflow.Containers = append([]ContainerProgress(nil), workflow.Containers...)
	workflow.Events = append([]WorkflowEvent(nil), workflow.Events...)
	return workflow
}
