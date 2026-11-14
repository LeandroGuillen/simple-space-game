package game

import (
	"encoding/json"
	"testing"

	. "ssg/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// warEventFields returns, per owner, the structured fields of this turn's
// declared_war events as serialized (so the test reads the JSON contract, not
// the report text).
func warEventFields(t *testing.T, g *Game) map[uint]map[string]any {
	t.Helper()
	out := map[uint]map[string]any{}
	for _, event := range g.TurnEvents {
		if event.Kind != "declared_war" {
			continue
		}
		data, err := json.Marshal(event)
		require.NoError(t, err)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(data, &raw))
		delete(raw, "text")
		delete(raw, "owner")
		delete(raw, "kind")
		delete(raw, "star_id")
		out[event.Owner] = raw
	}
	return out
}

func TestDeclaredWarEventsCarryWhoDeclared(t *testing.T) {
	g := multiPlayerGame(t, 3, 30)
	meet(t, g, 1, 2)
	meet(t, g, 1, 3)
	meet(t, g, 2, 3)

	submitAll(t, g, map[uint]Commands{1: declareWarJSON(t, 2)})
	assert.Equal(t, map[uint]map[string]any{
		1: {"cause": "declared", "actor_id": float64(1), "other_id": float64(2)},
		2: {"cause": "declared", "actor_id": float64(1), "other_id": float64(1)},
	}, warEventFields(t, g))

	submitAll(t, g, map[uint]Commands{2: declareWarJSON(t, 3), 3: declareWarJSON(t, 2)})
	assert.Equal(t, map[uint]map[string]any{
		2: {"cause": "mutual", "other_id": float64(3)},
		3: {"cause": "mutual", "other_id": float64(2)},
	}, warEventFields(t, g))
}

func TestAutoDeclaredWarEventIsAutomatic(t *testing.T) {
	g, _ := gateGame(t, false)
	g.resolveStarBattles()
	assert.Equal(t, map[uint]map[string]any{
		1: {"cause": "automatic", "other_id": float64(2)},
		2: {"cause": "automatic", "other_id": float64(1)},
	}, warEventFields(t, g))
}
