package routing

import (
	"testing"

	"github.com/cartodeck/cartodeck/services/api/internal/models"
)

func TestComputeDirectionsMultiFloorAccessible(t *testing.T) {
	f0 := models.Floor{ID: "f0", LevelNumber: 0, Label: "Ground Floor"}
	f2 := models.Floor{ID: "f2", LevelNumber: 2, Label: "Floor 2"}

	x0, y0 := 0.1, 0.9
	x2, y2 := 0.8, 0.2
	from := models.Spot{ID: "s0", FloorID: &f0.ID, Name: "Main Entrance", XNorm: &x0, YNorm: &y0}
	to := models.Spot{ID: "s2", FloorID: &f2.ID, Name: "Food Court", XNorm: &x2, YNorm: &y2}

	connectors := []models.Connector{
		{
			ID:            "c-stairs",
			ShaftCode:     "STAIRS_1",
			ConnectorType: "stairs",
			Nodes: []models.ConnectorNode{
				{FloorID: "f0", XNorm: 0.2, YNorm: 0.5},
				{FloorID: "f2", XNorm: 0.2, YNorm: 0.5},
			},
		},
		{
			ID:            "c-elev",
			ShaftCode:     "ELEVATOR_A",
			ConnectorType: "elevator",
			Nodes: []models.ConnectorNode{
				{FloorID: "f0", XNorm: 0.5, YNorm: 0.5},
				{FloorID: "f2", XNorm: 0.5, YNorm: 0.5},
			},
		},
	}

	steps, err := ComputeDirections([]models.Floor{f0, f2}, connectors, from, to, true)
	if err != nil {
		t.Fatalf("expected accessible route, got error: %v", err)
	}
	if len(steps) != 4 {
		t.Fatalf("expected 4 steps (start, walk, connector, arrive), got %d", len(steps))
	}
	if steps[2].ConnectorType != "elevator" {
		t.Fatalf("expected elevator connector when accessible=true, got %q", steps[2].ConnectorType)
	}
}
