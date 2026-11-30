package graph

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require
// here.
import (
	"portAnalytics/graph/model"
)

type Resolver struct {
	vessels []*model.Vessel
}

func NewResolver() *Resolver {
	berth1 := model.Berth{
		ID:       "133",
		Name:     "berth1",
		Terminal: "01",
		Capacity: 11,
	}
	berth2 := model.Berth{
		ID:       "134",
		Name:     "berth2",
		Terminal: "02",
		Capacity: 12,
	}
	eta1 := "2026-12-01T08:00:00Z"
	vessel1 := &model.Vessel{
		Name:      "italianVessel",
		ID:        "123",
		ImoNumber: "1234",
		Status:    "ARRIVING",
		Eta:       &eta1,
		Berth:     &berth1,
	}
	vessel2 := &model.Vessel{
		Name:      "frenchVessel",
		ID:        "124",
		ImoNumber: "1244",
		Status:    "DOCKED",
		Berth:     &berth2,
	}
	vessel3 := &model.Vessel{
		Name:      "englishVessel",
		ID:        "125",
		ImoNumber: "1245",
		Status:    "DEPARTED",
	}

	return &Resolver{
		vessels: []*model.Vessel{vessel1, vessel2, vessel3},
	}
}
