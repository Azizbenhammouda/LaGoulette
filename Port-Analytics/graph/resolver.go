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
	eta1 := "2026-12-01T08:00:00Z"
	vessel1 := &model.Vessel{
		Name:      "italianVessel",
		ID:        "123",
		ImoNumber: "1234",
		Status:    "ARRIVING",
		Eta:       &eta1,
	}
	vessel2 := &model.Vessel{
		Name:      "frenchVessel",
		ID:        "124",
		ImoNumber: "1244",
		Status:    "DOCKED",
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
