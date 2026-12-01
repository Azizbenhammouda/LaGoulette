package vessel

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type vesselRepositoryStub struct {
	vessels map[uuid.UUID]*Vessel
	byIMO   map[string]uuid.UUID
	updated *Vessel
}

func newVesselRepositoryStub() *vesselRepositoryStub {
	return &vesselRepositoryStub{
		vessels: make(map[uuid.UUID]*Vessel),
		byIMO:   make(map[string]uuid.UUID),
	}
}

func (r *vesselRepositoryStub) Create(v *Vessel) error {
	if _, exists := r.byIMO[v.IMO]; exists {
		return gorm.ErrDuplicatedKey
	}
	v.ID = uuid.New()
	r.vessels[v.ID] = cloneVessel(v)
	r.byIMO[v.IMO] = v.ID
	return nil
}

func (r *vesselRepositoryStub) GetByID(id uuid.UUID) (*Vessel, error) {
	v, ok := r.vessels[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return cloneVessel(v), nil
}

func (r *vesselRepositoryStub) GetByIMO(imo string) (*Vessel, error) {
	id, ok := r.byIMO[imo]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return cloneVessel(r.vessels[id]), nil
}

func (r *vesselRepositoryStub) List() ([]Vessel, error) {
	return nil, nil
}

func (r *vesselRepositoryStub) ListInPort() ([]Vessel, error) {
	return nil, nil
}

func (r *vesselRepositoryStub) Update(v *Vessel) error {
	if _, ok := r.vessels[v.ID]; !ok {
		return gorm.ErrRecordNotFound
	}
	r.updated = cloneVessel(v)
	r.vessels[v.ID] = cloneVessel(v)
	return nil
}

func (r *vesselRepositoryStub) Delete(id uuid.UUID) error {
	if _, ok := r.vessels[id]; !ok {
		return gorm.ErrRecordNotFound
	}
	delete(r.vessels, id)
	return nil
}

func cloneVessel(v *Vessel) *Vessel {
	clone := *v
	if v.Arrival != nil {
		arrival := *v.Arrival
		clone.Arrival = &arrival
	}
	if v.Departure != nil {
		departure := *v.Departure
		clone.Departure = &departure
	}
	return &clone
}

func TestRegisterValidatesAndNormalizesInput(t *testing.T) {
	repo := newVesselRepositoryStub()
	service := NewVesselService(repo)

	if _, err := service.Register(RegisterInput{IMO: " ", Name: "Ship"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected invalid input, got %v", err)
	}

	vessel, err := service.Register(RegisterInput{IMO: "  IMO-123  ", Name: "  Test vessel  "})
	if err != nil {
		t.Fatal(err)
	}
	if vessel.IMO != "IMO-123" || vessel.Name != "Test vessel" || !vessel.Status || vessel.Arrival == nil {
		t.Fatalf("unexpected registered vessel: %+v", vessel)
	}
}

func TestUpdateArrivalAndDepartureKeepStatusConsistent(t *testing.T) {
	repo := newVesselRepositoryStub()
	id := uuid.New()
	priorDeparture := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo.vessels[id] = &Vessel{ID: id, IMO: "IMO-123", Status: false, Departure: &priorDeparture}
	service := NewVesselService(repo)

	arrival := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	if err := service.Update(id, RequestUpdate{Arrival: &arrival}); err != nil {
		t.Fatal(err)
	}
	if !repo.updated.Status || repo.updated.Arrival == nil || !repo.updated.Arrival.Equal(arrival) || repo.updated.Departure != nil {
		t.Fatalf("arrival did not restore in-port state: %+v", repo.updated)
	}

	departure := time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC)
	if err := service.Update(id, RequestUpdate{Departure: &departure}); err != nil {
		t.Fatal(err)
	}
	if repo.updated.Status || repo.updated.Departure == nil || !repo.updated.Departure.Equal(departure) {
		t.Fatalf("departure did not clear in-port state: %+v", repo.updated)
	}
}

func TestUpdateRejectsEmptyOrConflictingRequests(t *testing.T) {
	repo := newVesselRepositoryStub()
	id := uuid.New()
	repo.vessels[id] = &Vessel{ID: id, IMO: "IMO-123"}
	service := NewVesselService(repo)
	arrival := time.Now()
	departure := arrival.Add(time.Hour)

	for _, update := range []RequestUpdate{
		{},
		{Arrival: &arrival, Departure: &departure},
		{Arrival: &arrival, Status: boolPointer(false)},
		{Departure: &departure, Status: boolPointer(true)},
	} {
		if err := service.Update(id, update); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input for %+v, got %v", update, err)
		}
	}
	if repo.updated != nil {
		t.Fatal("invalid updates must not be persisted")
	}
}

func boolPointer(value bool) *bool {
	return &value
}
