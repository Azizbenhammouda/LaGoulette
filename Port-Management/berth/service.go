package berth

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrBerthNotAvailable = errors.New("berth is not available")
	ErrBerthNotFound     = errors.New("berth does not exist")
	ErrBerthExists       = errors.New("berth with this name already exists")
	ErrBerthOccupied     = errors.New("occupied berth cannot be deleted")
	ErrInvalidInput      = errors.New("invalid berth input")
)

type CreateBerthInput struct {
	Name     string `json:"name"`
	Terminal string `json:"terminal"`
}

type UpdateBerthInput struct {
	Name     *string `json:"name,omitempty"`
	Terminal *string `json:"terminal,omitempty"`
}

type BerthService interface {
	Create(CreateBerthInput) (*Berth, error)
	List() ([]Berth, error)
	ListAvailable() ([]Berth, error)
	Get(uuid.UUID) (*Berth, error)
	Update(uuid.UUID, UpdateBerthInput) error
	Delete(uuid.UUID) error
	ReserveBerth(string) (*Berth, error)
	ReleaseBerth(uuid.UUID) (*Berth, error)
	GetReserve(uuid.UUID) (*Berth, error)
}

type berthService struct {
	repo BerthRepository
}

func NewBerthService(repo BerthRepository) BerthService {
	return berthService{
		repo: repo,
	}
}

func (bs berthService) Create(input CreateBerthInput) (*Berth, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Terminal = strings.TrimSpace(input.Terminal)
	if input.Name == "" || input.Terminal == "" {
		return nil, ErrInvalidInput
	}
	b := &Berth{
		Name:     input.Name,
		Terminal: input.Terminal,
		Status:   StatusAvailable,
	}
	if err := bs.repo.Create(b); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrBerthExists
		}
		return nil, err
	}
	return b, nil
}

func (bs berthService) List() ([]Berth, error) {
	return bs.repo.List()
}

func (bs berthService) ListAvailable() ([]Berth, error) {
	return bs.repo.ListByStatus(StatusAvailable)
}

func (bs berthService) Get(id uuid.UUID) (*Berth, error) {
	b, err := bs.repo.GetByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrBerthNotFound
	}
	return b, err
}

func (bs berthService) Update(id uuid.UUID, input UpdateBerthInput) error {
	if input.Name == nil && input.Terminal == nil {
		return ErrInvalidInput
	}
	b, err := bs.Get(id)
	if err != nil {
		return err
	}
	if input.Name != nil {
		b.Name = strings.TrimSpace(*input.Name)
		if b.Name == "" {
			return ErrInvalidInput
		}
	}
	if input.Terminal != nil {
		b.Terminal = strings.TrimSpace(*input.Terminal)
		if b.Terminal == "" {
			return ErrInvalidInput
		}
	}
	if err := bs.repo.Update(b); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrBerthExists
		}
		return err
	}
	return nil
}

func (bs berthService) Delete(id uuid.UUID) error {
	b, err := bs.Get(id)
	if err != nil {
		return err
	}
	if b.Status == StatusOccupied {
		return ErrBerthOccupied
	}
	if b.Status != StatusAvailable {
		return ErrBerthNotAvailable
	}
	if err := bs.repo.Delete(id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrBerthNotAvailable
		}
		return err
	}
	return nil
}

func (bs berthService) ReserveBerth(name string) (*Berth, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidInput
	}
	_, err := bs.repo.GetByName(name)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBerthNotFound
		}
		return nil, err
	}
	b, reserved, err := bs.repo.Reserve(name)
	if err != nil {
		return nil, err
	}
	if !reserved {
		return nil, ErrBerthNotAvailable
	}
	return b, nil
}

func (bs berthService) GetReserve(id uuid.UUID) (*Berth, error) {
	b, err := bs.repo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBerthNotFound
		}
		return nil, err
	}
	if b.Status != StatusOccupied {
		return nil, ErrBerthNotAvailable
	}
	return b, nil
}

func (bs berthService) ReleaseBerth(id uuid.UUID) (*Berth, error) {
	b, err := bs.Get(id)
	if err != nil {
		return nil, err
	}
	if b.Status != StatusOccupied {
		return nil, ErrBerthNotAvailable
	}
	released, ok, err := bs.repo.Release(id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrBerthNotAvailable
	}
	return released, nil
}
