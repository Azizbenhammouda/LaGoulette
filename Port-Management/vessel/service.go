package vessel

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInvalidInput   = errors.New("invalid input")
	ErrVesselNotFound = errors.New("vessel not found")
	ErrVesselExists   = errors.New("vessel with this IMO already exists")
)

type RegisterInput struct {
	IMO        string `json:"imo"`
	Name       string `json:"name"`
	Flag       string `json:"flag"`
	VesselType string `json:"vessel_type"`
}
type RequestUpdate struct {
	Name       *string    `json:"name,omitempty"`
	Status     *bool      `json:"status,omitempty"`
	Flag       *string    `json:"flag,omitempty"`
	VesselType *string    `json:"vessel_type,omitempty"`
	Arrival    *time.Time `json:"arrival,omitempty"`
	Departure  *time.Time `json:"departure,omitempty"`
}
type VesselService interface {
	Register(RegisterInput) (*Vessel, error)
	GetVessel(uuid.UUID) (*Vessel, error)
	ListVessels() ([]Vessel, error)
	ListVesselsInPort() ([]Vessel, error)
	Delete(uuid.UUID) error
	Update(uuid.UUID, RequestUpdate) error
}
type vesselService struct {
	repo VesselRepository
}

func NewVesselService(repo VesselRepository) VesselService {
	return vesselService{
		repo: repo,
	}
}
func (vs vesselService) Register(input RegisterInput) (*Vessel, error) {
	input.IMO = strings.TrimSpace(input.IMO)
	input.Name = strings.TrimSpace(input.Name)
	input.Flag = strings.TrimSpace(input.Flag)
	input.VesselType = strings.TrimSpace(input.VesselType)
	if input.IMO == "" || input.Name == "" {
		return nil, ErrInvalidInput
	}

	existingVessel, err := vs.repo.GetByIMO(input.IMO)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if existingVessel != nil {
		return nil, ErrVesselExists
	}
	arriv := time.Now()
	v := Vessel{
		IMO:        input.IMO,
		Name:       input.Name,
		Flag:       input.Flag,
		VesselType: input.VesselType,
		Status:     true,
		Arrival:    &arriv,
	}
	err = vs.repo.Create(&v)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrVesselExists
		}
		return nil, err
	}
	return &v, nil
}
func (vs vesselService) GetVessel(id uuid.UUID) (*Vessel, error) {
	v, err := vs.repo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrVesselNotFound
		}
		return nil, err
	}
	return v, nil
}
func (vs vesselService) ListVessels() ([]Vessel, error) {
	return vs.repo.List()
}
func (vs vesselService) ListVesselsInPort() ([]Vessel, error) {
	return vs.repo.ListInPort()
}
func (vs vesselService) Delete(id uuid.UUID) error {
	err := vs.repo.Delete(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrVesselNotFound
		}
		return err
	}
	return nil
}
func (vs vesselService) Update(id uuid.UUID, req RequestUpdate) error {
	if req.Name == nil && req.Status == nil && req.Flag == nil && req.VesselType == nil &&
		req.Arrival == nil && req.Departure == nil {
		return ErrInvalidInput
	}
	if req.Arrival != nil && req.Departure != nil {
		return ErrInvalidInput
	}
	if req.Arrival != nil && req.Status != nil && !*req.Status {
		return ErrInvalidInput
	}
	if req.Departure != nil && req.Status != nil && *req.Status {
		return ErrInvalidInput
	}

	v, err := vs.repo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrVesselNotFound
		}
		return err
	}
	if req.Arrival != nil && v.Departure != nil && req.Arrival.Before(*v.Departure) {
		return ErrInvalidInput
	}
	if req.Departure != nil && v.Arrival != nil && req.Departure.Before(*v.Arrival) {
		return ErrInvalidInput
	}
	if req.Name != nil {
		v.Name = strings.TrimSpace(*req.Name)
		if v.Name == "" {
			return ErrInvalidInput
		}
	}
	if req.Flag != nil {
		v.Flag = strings.TrimSpace(*req.Flag)
	}
	if req.VesselType != nil {
		v.VesselType = strings.TrimSpace(*req.VesselType)
	}
	if req.Departure != nil {
		v.Departure = req.Departure
		v.Status = false
	}
	if req.Arrival != nil {
		v.Arrival = req.Arrival
		v.Departure = nil
		v.Status = true
	}
	if req.Status != nil {
		v.Status = *req.Status
	}
	if err := vs.repo.Update(v); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrVesselExists
		}
		return err
	}
	return nil
}
