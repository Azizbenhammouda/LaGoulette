package berth

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type berthRepositoryStub struct {
	berths map[uuid.UUID]*Berth
}

func newBerthRepositoryStub() *berthRepositoryStub {
	return &berthRepositoryStub{berths: make(map[uuid.UUID]*Berth)}
}

func (r *berthRepositoryStub) Create(b *Berth) error {
	for _, existing := range r.berths {
		if existing.Name == b.Name {
			return gorm.ErrDuplicatedKey
		}
	}
	b.ID = uuid.New()
	r.berths[b.ID] = cloneBerth(b)
	return nil
}

func (r *berthRepositoryStub) Update(b *Berth) error {
	if _, ok := r.berths[b.ID]; !ok {
		return gorm.ErrRecordNotFound
	}
	r.berths[b.ID] = cloneBerth(b)
	return nil
}

func (r *berthRepositoryStub) Delete(id uuid.UUID) error {
	b, ok := r.berths[id]
	if !ok || b.Status != StatusAvailable {
		return gorm.ErrRecordNotFound
	}
	delete(r.berths, id)
	return nil
}

func (r *berthRepositoryStub) List() ([]Berth, error) {
	result := make([]Berth, 0, len(r.berths))
	for _, b := range r.berths {
		result = append(result, *cloneBerth(b))
	}
	return result, nil
}

func (r *berthRepositoryStub) GetByID(id uuid.UUID) (*Berth, error) {
	b, ok := r.berths[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return cloneBerth(b), nil
}

func (r *berthRepositoryStub) GetByName(name string) (*Berth, error) {
	for _, b := range r.berths {
		if b.Name == name {
			return cloneBerth(b), nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *berthRepositoryStub) ListByStatus(status string) ([]Berth, error) {
	result := make([]Berth, 0)
	for _, b := range r.berths {
		if b.Status == status {
			result = append(result, *cloneBerth(b))
		}
	}
	return result, nil
}

func (r *berthRepositoryStub) Reserve(name string) (*Berth, bool, error) {
	for id, b := range r.berths {
		if b.Name == name && b.Status == StatusAvailable {
			b.Status = StatusOccupied
			r.berths[id] = b
			return cloneBerth(b), true, nil
		}
	}
	return nil, false, nil
}

func (r *berthRepositoryStub) Release(id uuid.UUID) (*Berth, bool, error) {
	b, ok := r.berths[id]
	if !ok || b.Status != StatusOccupied {
		return nil, false, nil
	}
	b.Status = StatusAvailable
	r.berths[id] = b
	return cloneBerth(b), true, nil
}

func cloneBerth(b *Berth) *Berth {
	clone := *b
	return &clone
}

func TestCreateBerthDefaultsToAvailable(t *testing.T) {
	service := NewBerthService(newBerthRepositoryStub())
	if _, err := service.Create(CreateBerthInput{Name: " ", Terminal: "T1"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected invalid input, got %v", err)
	}

	b, err := service.Create(CreateBerthInput{Name: "  B-01 ", Terminal: " T1 "})
	if err != nil {
		t.Fatal(err)
	}
	if b.Name != "B-01" || b.Terminal != "T1" || b.Status != StatusAvailable {
		t.Fatalf("unexpected created berth: %+v", b)
	}
}

func TestReserveReleaseAndPreventDeletingOccupiedBerth(t *testing.T) {
	repo := newBerthRepositoryStub()
	service := NewBerthService(repo)
	b, err := service.Create(CreateBerthInput{Name: "B-01", Terminal: "T1"})
	if err != nil {
		t.Fatal(err)
	}

	reserved, err := service.ReserveBerth(" B-01 ")
	if err != nil || reserved.Status != StatusOccupied {
		t.Fatalf("expected berth reservation, got berth=%+v err=%v", reserved, err)
	}
	if err := service.Delete(b.ID); !errors.Is(err, ErrBerthOccupied) {
		t.Fatalf("expected occupied berth deletion to be rejected, got %v", err)
	}

	released, err := service.ReleaseBerth(b.ID)
	if err != nil || released.Status != StatusAvailable {
		t.Fatalf("expected berth release, got berth=%+v err=%v", released, err)
	}
	if err := service.Delete(b.ID); err != nil {
		t.Fatalf("expected available berth deletion, got %v", err)
	}
}

func TestDecodeBerthNameSupportsExistingAndObjectRequests(t *testing.T) {
	for _, body := range []string{`"B-01"`, `{"name":"B-01"}`} {
		name, err := decodeBerthName(strings.NewReader(body))
		if err != nil || name != "B-01" {
			t.Fatalf("decodeBerthName(%s) = %q, %v", body, name, err)
		}
	}
	if _, err := decodeBerthName(strings.NewReader(`{"name":" "}`)); err == nil {
		t.Fatal("expected empty berth name to be rejected")
	}
}
