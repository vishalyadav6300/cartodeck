package routing

import (
	"fmt"
	"math"

	"github.com/cartodeck/cartodeck/services/api/internal/models"
)

// ComputeDirections builds step-by-step indoor guidance between two spots across one or more floors.
func ComputeDirections(
	floors []models.Floor,
	connectors []models.Connector,
	fromSpot models.Spot,
	toSpot models.Spot,
	accessibleOnly bool,
) ([]models.DirectionStep, error) {
	if fromSpot.FloorID == nil || toSpot.FloorID == nil {
		return nil, fmt.Errorf("both origin and destination spots must be assigned to a floor")
	}

	floorMap := make(map[string]models.Floor, len(floors))
	for _, f := range floors {
		floorMap[f.ID] = f
	}

	fromFloor, ok1 := floorMap[*fromSpot.FloorID]
	toFloor, ok2 := floorMap[*toSpot.FloorID]
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("floor metadata not found")
	}

	fx, fy := coordOrCenter(fromSpot)
	tx, ty := coordOrCenter(toSpot)

	// Same-floor direct walk.
	if fromFloor.ID == toFloor.ID {
		return []models.DirectionStep{
			{
				FloorID:     fromFloor.ID,
				FloorLabel:  fromFloor.Label,
				LevelNumber: fromFloor.LevelNumber,
				Action:      "start",
				Instruction: fmt.Sprintf("Start at %s on %s", fromSpot.Name, fromFloor.Label),
				FromX:       fx,
				FromY:       fy,
				ToX:         fx,
				ToY:         fy,
			},
			{
				FloorID:     toFloor.ID,
				FloorLabel:  toFloor.Label,
				LevelNumber: toFloor.LevelNumber,
				Action:      "arrive",
				Instruction: fmt.Sprintf("Walk on %s to %s", toFloor.Label, toSpot.Name),
				FromX:       fx,
				FromY:       fy,
				ToX:         tx,
				ToY:         ty,
			},
		}, nil
	}

	// Multi-floor BFS over floor graph connected by shaft connectors.
	type edge struct {
		connector models.Connector
		fromNode  models.ConnectorNode
		toNode    models.ConnectorNode
	}
	adj := make(map[string][]edge)
	for _, c := range connectors {
		if accessibleOnly && c.ConnectorType == "stairs" {
			continue
		}
		for i := range c.Nodes {
			for j := range c.Nodes {
				if i == j {
					continue
				}
				adj[c.Nodes[i].FloorID] = append(adj[c.Nodes[i].FloorID], edge{
					connector: c,
					fromNode:  c.Nodes[i],
					toNode:    c.Nodes[j],
				})
			}
		}
	}

	// BFS shortest hop path between floors, picking closest node on tie.
	type state struct {
		floorID string
		path    []edge
	}
	visited := map[string]bool{fromFloor.ID: true}
	queue := []state{{floorID: fromFloor.ID}}
	var chosenPath []edge

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.floorID == toFloor.ID {
			chosenPath = cur.path
			break
		}
		for _, e := range adj[cur.floorID] {
			if visited[e.toNode.FloorID] {
				continue
			}
			visited[e.toNode.FloorID] = true
			nextPath := append(append([]edge{}, cur.path...), e)
			queue = append(queue, state{floorID: e.toNode.FloorID, path: nextPath})
		}
	}

	if len(chosenPath) == 0 {
		return nil, fmt.Errorf("no connected %s path between %s and %s",
			accessibilityLabel(accessibleOnly), fromFloor.Label, toFloor.Label)
	}

	steps := []models.DirectionStep{
		{
			FloorID:     fromFloor.ID,
			FloorLabel:  fromFloor.Label,
			LevelNumber: fromFloor.LevelNumber,
			Action:      "start",
			Instruction: fmt.Sprintf("Start at %s on %s", fromSpot.Name, fromFloor.Label),
			FromX:       fx,
			FromY:       fy,
			ToX:         fx,
			ToY:         fy,
		},
	}

	curX, curY := fx, fy
	for _, leg := range chosenPath {
		srcFloor := floorMap[leg.fromNode.FloorID]
		dstFloor := floorMap[leg.toNode.FloorID]

		if math.Hypot(curX-leg.fromNode.XNorm, curY-leg.fromNode.YNorm) > 0.01 {
			steps = append(steps, models.DirectionStep{
				FloorID:     srcFloor.ID,
				FloorLabel:  srcFloor.Label,
				LevelNumber: srcFloor.LevelNumber,
				Action:      "walk",
				Instruction: fmt.Sprintf("Walk to %s (%s) on %s", leg.connector.ShaftCode, leg.connector.ConnectorType, srcFloor.Label),
				FromX:       curX,
				FromY:       curY,
				ToX:         leg.fromNode.XNorm,
				ToY:         leg.fromNode.YNorm,
			})
		}

		verb := "Take"
		if dstFloor.LevelNumber > srcFloor.LevelNumber {
			verb = "Go up via"
		} else if dstFloor.LevelNumber < srcFloor.LevelNumber {
			verb = "Go down via"
		}
		steps = append(steps, models.DirectionStep{
			FloorID:       dstFloor.ID,
			FloorLabel:    dstFloor.Label,
			LevelNumber:   dstFloor.LevelNumber,
			Action:        "connector",
			ConnectorType: leg.connector.ConnectorType,
			Instruction:   fmt.Sprintf("%s %s (%s) to %s", verb, leg.connector.ShaftCode, leg.connector.ConnectorType, dstFloor.Label),
			FromX:         leg.fromNode.XNorm,
			FromY:         leg.fromNode.YNorm,
			ToX:           leg.toNode.XNorm,
			ToY:           leg.toNode.YNorm,
		})
		curX, curY = leg.toNode.XNorm, leg.toNode.YNorm
	}

	steps = append(steps, models.DirectionStep{
		FloorID:     toFloor.ID,
		FloorLabel:  toFloor.Label,
		LevelNumber: toFloor.LevelNumber,
		Action:      "arrive",
		Instruction: fmt.Sprintf("Walk on %s to %s", toFloor.Label, toSpot.Name),
		FromX:       curX,
		FromY:       curY,
		ToX:         tx,
		ToY:         ty,
	})

	return steps, nil
}

func coordOrCenter(s models.Spot) (float64, float64) {
	x, y := 0.5, 0.5
	if s.XNorm != nil {
		x = *s.XNorm
	}
	if s.YNorm != nil {
		y = *s.YNorm
	}
	return x, y
}

func accessibilityLabel(accessibleOnly bool) string {
	if accessibleOnly {
		return "wheelchair-accessible"
	}
	return "indoor"
}
