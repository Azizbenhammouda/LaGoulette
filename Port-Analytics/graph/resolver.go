package graph

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require
// here.
import (
	"portAnalytics/graph/model"
	"sync"
)

type Resolver struct {
	mu         sync.RWMutex
	vessels    []*model.Vessel
	berths     []*model.Berth
	containers map[string][]*model.Container        // key: vessel ID
	trucks     map[string][]*model.TruckAppointment // key: container ID
	alerts     map[string][]*model.OperationalAlert // key: vessel ID
}

func NewResolver() *Resolver {
	berth1 := &model.Berth{
		ID:       "133",
		Name:     "berth1",
		Terminal: "01",
		Status:   "occupied",
	}
	berth2 := &model.Berth{
		ID:       "134",
		Name:     "berth2",
		Terminal: "02",
		Status:   "available",
	}

	eta1 := "2026-12-01T08:00:00Z"
	vessel1 := &model.Vessel{
		ID:        "123",
		Name:      "italianVessel",
		ImoNumber: "1234",
		Status:    "ARRIVING",
		Eta:       &eta1,
		Berth:     berth1,
	}
	vessel2 := &model.Vessel{
		ID:        "124",
		Name:      "frenchVessel",
		ImoNumber: "1244",
		Status:    "DOCKED",
		Berth:     berth2,
	}
	vessel3 := &model.Vessel{
		ID:        "125",
		Name:      "englishVessel",
		ImoNumber: "1245",
		Status:    "DEPARTED",
	}

	containers := map[string][]*model.Container{
		"123": {
			{ID: "c1", ContainerNumber: "MSCU1234567", CargoType: "DRY", Status: "UNLOADED", CustomsStatus: "PENDING"},
			{ID: "c2", ContainerNumber: "MSCU7654321", CargoType: "REEFER", Status: "STORED", CustomsStatus: "CLEARED"},
		},
		"124": {
			{ID: "c3", ContainerNumber: "CMAU1112223", CargoType: "DRY", Status: "EXPECTED", CustomsStatus: "PENDING"},
		},
		// "125" has no entry: a vessel with no containers
	}

	trucks := map[string][]*model.TruckAppointment{
		"c2": {
			{
				ID:          "t1",
				ContainerID: "c2",
				TruckPlate:  "123 TUN 4567",
				DriverName:  "Ali Ben Salah",
				ScheduledAt: "2026-12-02T09:00:00Z",
				Status:      "SCHEDULED",
			},
		},
	}

	alerts := map[string][]*model.OperationalAlert{
		"123": {
			{
				ID:        "a1",
				VesselID:  stringPointer("123"),
				Message:   "Customs clearance is still pending for one container",
				Severity:  "WARNING",
				Status:    "ACTIVE",
				CreatedAt: "2026-12-01T08:30:00Z",
			},
		},
	}

	return &Resolver{
		vessels:    []*model.Vessel{vessel1, vessel2, vessel3},
		berths:     []*model.Berth{berth1, berth2},
		containers: containers,
		trucks:     trucks,
		alerts:     alerts,
	}
}

func stringPointer(value string) *string {
	return &value
}
