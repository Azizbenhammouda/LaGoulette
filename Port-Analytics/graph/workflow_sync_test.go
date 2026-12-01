package graph

import (
	"context"
	"testing"

	"portAnalytics/graph/model"
)

func TestUpsertWorkflowVesselPublishesConsolidatedProfile(t *testing.T) {
	resolver := NewResolver()
	vessel := &model.Vessel{
		ID:               "arrival-vessel-1",
		Name:             "MSC-042",
		ImoNumber:        "7654321",
		Status:           "ARRIVING",
		CustomsClearance: "CLEARED",
		Berth: &model.Berth{
			ID:       "berth-1",
			Name:     "Berth-A1",
			Terminal: "Container Terminal",
			Status:   "occupied",
		},
		Containers: []*model.Container{
			{
				ID:              "container-1",
				ContainerNumber: "SPT765432101",
				CargoType:       "GENERAL",
				Status:          "EXPECTED",
				CustomsStatus:   "CLEARED",
			},
		},
	}
	if err := resolver.UpsertWorkflowVessel(vessel); err != nil {
		t.Fatal(err)
	}
	result, err := resolver.Query().Vessel(context.Background(), vessel.ID)
	if err != nil || result == nil {
		t.Fatalf("vessel was not published: result=%+v err=%v", result, err)
	}
	count, err := resolver.Vessel().ContainerCount(context.Background(), result)
	if err != nil || count != 1 {
		t.Fatalf("unexpected container count %d (err=%v)", count, err)
	}
	clearance, err := resolver.Vessel().CustomsClearance(context.Background(), result)
	if err != nil || clearance != "CLEARED" {
		t.Fatalf("unexpected customs clearance %q (err=%v)", clearance, err)
	}
	if result.Berth == nil || result.Berth.Name != "Berth-A1" {
		t.Fatalf("berth assignment missing from vessel: %+v", result.Berth)
	}

	updated := *vessel
	updated.Status = "DOCKED"
	if err := resolver.UpsertWorkflowVessel(&updated); err != nil {
		t.Fatal(err)
	}
	vessels, err := resolver.Query().Vessels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(vessels) != 4 {
		t.Fatalf("upsert duplicated vessel with same IMO; got %d vessels", len(vessels))
	}
	updatedResult, err := resolver.Query().Vessel(context.Background(), vessel.ID)
	if err != nil || updatedResult.Status != "DOCKED" {
		t.Fatalf("workflow update was not visible: vessel=%+v err=%v", updatedResult, err)
	}
}
