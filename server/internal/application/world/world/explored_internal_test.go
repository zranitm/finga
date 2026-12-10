package world

import (
	"testing"

	model "finga/internal/model/world"
)

func TestANewerCheckpointKeepsTheExploredCellsOfTheOneItReplaces(t *testing.T) {
	cave := &model.ExploredRecord{Place: "cave", Count: 4}
	if got := keepExplored(model.Checkpoint{Explored: cave}, model.Checkpoint{}); got.Explored != cave {
		t.Fatalf("explored %v after a checkpoint with none replaced one with them, want them kept", got.Explored)
	}
	newer := &model.ExploredRecord{Place: "cave", Count: 9}
	if got := keepExplored(model.Checkpoint{Explored: cave}, model.Checkpoint{Explored: newer}); got.Explored != newer {
		t.Fatalf("explored %v, want the newer's", got.Explored)
	}
}
