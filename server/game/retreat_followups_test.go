package game

import (
	"testing"

	. "ssg/model"

	"github.com/stretchr/testify/require"
)

// --- PreviousStarID bookkeeping ---

func TestFleetSplitChildKeepsParentPreviousStar(t *testing.T) {
	g := fuelTestGame(t)
	parent := g.Fleets[0]
	parent.Ships = append(parent.Ships, parent.Ships[0], parent.Ships[0])
	parent.PreviousStarID = 3

	// Split off one ship while the parent stays in orbit.
	require.NoError(t, g.issueFleetMove(1, &FleetMoveCommand{FleetID: parent.ID, DestinationStarID: 2, ShipIndexes: uShips(0)}))
	require.Len(t, g.Fleets, 2)
	child := g.Fleets[1]
	require.Equal(t, uint(3), child.PreviousStarID, "orbit split")

	// Grouped split (several orders for the same fleet).
	parent.Ships = append(parent.Ships, parent.Ships[0])
	before := len(g.Fleets)
	require.NoError(t, g.issueFleetMoveCommands(1, []*FleetMoveCommand{
		{FleetID: parent.ID, DestinationStarID: 2, ShipIndexes: uShips(0)},
		{FleetID: parent.ID, DestinationStarID: 2, ShipIndexes: uShips(1)},
	}))
	require.Greater(t, len(g.Fleets), before)
	for _, fleet := range g.Fleets[before:] {
		require.Equal(t, uint(3), fleet.PreviousStarID, "grouped split")
	}
}

func TestFleetRecallIntoNewOrbitFleetKeepsPreviousStar(t *testing.T) {
	g := fuelTestGame(t)
	fleet := g.Fleets[0]
	fleet.Ships = append(fleet.Ships, fleet.Ships[0])
	fleet.PreviousStarID = 3
	require.NoError(t, g.issueFleetMove(1, &FleetMoveCommand{FleetID: fleet.ID, DestinationStarID: 2}))
	require.NoError(t, g.issueFleetMove(1, &FleetMoveCommand{FleetID: fleet.ID, DestinationStarID: 1, ShipIndexes: uShips(0)}))
	orbit := g.findOrbitFleet(1, 1)
	require.NotNil(t, orbit)
	require.Equal(t, uint(3), orbit.PreviousStarID)
}

func TestNewlyBuiltFleetHasNoPreviousStar(t *testing.T) {
	g, star := retreatGame()
	g.addShipToOrbitFleet(1, star.ID, FleetShip{Name: "Fresh"})
	fleet := g.findOrbitFleet(1, star.ID)
	require.NotNil(t, fleet)
	require.Zero(t, fleet.PreviousStarID)
}

func TestArrivalMergeKeepsOrbitFleetPreviousStar(t *testing.T) {
	g, star := retreatGame()
	previous := g.Galaxy.Stars[1]
	other := &Star{ID: 7, Name: "Other", X: -40}
	g.Galaxy.Stars = append(g.Galaxy.Stars, other)

	orbit := addOrbitFleet(g, 1, star, []FleetShip{{Name: "Guard"}})
	orbit.PreviousStarID = other.ID
	arrival := addOrbitFleet(g, 1, previous, []FleetShip{{Name: "Arrival"}})
	require.NoError(t, g.beginFleetMovement(arrival, star.ID))
	for arrival.TurnsRemaining > 0 {
		g.advanceFleetMovements()
	}
	require.Len(t, orbit.Ships, 2)
	require.Equal(t, other.ID, orbit.PreviousStarID, "the orbit fleet keeps its own previous star")

	// An orbit fleet without a previous star adopts the arrival's.
	orbit.PreviousStarID = 0
	second := addOrbitFleet(g, 1, previous, []FleetShip{{Name: "Second"}})
	require.NoError(t, g.beginFleetMovement(second, star.ID))
	for second.TurnsRemaining > 0 {
		g.advanceFleetMovements()
	}
	require.Len(t, orbit.Ships, 3)
	require.Equal(t, previous.ID, orbit.PreviousStarID)
}

func TestLandTacticalRetreatsPreviousStar(t *testing.T) {
	g, star := retreatGame()
	held := g.Galaxy.Stars[1]
	held.Planets = []*Planet{retreatColony(held.ID)}
	other := &Star{ID: 7, Name: "Other", X: -40}
	g.Galaxy.Stars = append(g.Galaxy.Stars, other)

	addOrbitFleet(g, 1, star, []FleetShip{{Name: "Escape"}})
	addOrbitFleet(g, 2, star, []FleetShip{{Name: "Attacker"}})
	reserve := addOrbitFleet(g, 1, held, []FleetShip{{Name: "Reserve"}})
	reserve.PreviousStarID = other.ID

	battle := startRetreatBattle(g, star)
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	finished := retreatAction(t, g, battle, BattleAction{Type: "done"})
	require.Equal(t, TacticalBattleFinished, finished.Status)
	require.Equal(t, []FleetShip{{Name: "Reserve"}, {Name: "Escape"}}, reserve.Ships)
	require.Equal(t, other.ID, reserve.PreviousStarID, "an existing orbit fleet keeps its previous star")

	// Without an orbit fleet, the new retreat fleet came from the battle star.
	g, star = retreatGame()
	held = g.Galaxy.Stars[1]
	held.Planets = []*Planet{retreatColony(held.ID)}
	addOrbitFleet(g, 1, star, []FleetShip{{Name: "Escape"}})
	addOrbitFleet(g, 2, star, []FleetShip{{Name: "Attacker"}})
	battle = startRetreatBattle(g, star)
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	retreatAction(t, g, battle, BattleAction{Type: "done"})
	landed := g.findOrbitFleet(1, held.ID)
	require.NotNil(t, landed)
	require.Equal(t, star.ID, landed.PreviousStarID)
}

// --- destination lost before the ship leaves ---

// loseColony hands every planet at star to player 2.
func loseColony(star *Star) {
	for _, planet := range star.Planets {
		planet.Owner = 2
	}
}

func TestTacticalRetreatRecomputesLostColonyDestination(t *testing.T) {
	g, star := retreatGame()
	near := &Star{ID: 3, Name: "Near colony", X: 20, Planets: []*Planet{retreatColony(3)}}
	far := &Star{ID: 4, Name: "Far colony", X: 300, Planets: []*Planet{retreatColony(4)}}
	g.Galaxy.Stars = append(g.Galaxy.Stars, near, far)
	addOrbitFleet(g, 1, star, []FleetShip{{Name: "Escape"}})
	addOrbitFleet(g, 2, star, []FleetShip{{Name: "Attacker"}})

	battle := startRetreatBattle(g, star)
	escape := battle.CurrentShip()
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	require.Equal(t, near.ID, escape.RetreatDestinationStarID)
	loseColony(near)
	finished := retreatAction(t, g, battle, BattleAction{Type: "done"})

	require.Equal(t, TacticalBattleFinished, finished.Status)
	require.True(t, escape.Retreated)
	require.Equal(t, far.ID, escape.RetreatDestinationStarID)
	require.NotNil(t, g.findOrbitFleet(1, far.ID))
	require.Nil(t, g.findOrbitFleet(1, near.ID), "never land at a lost colony")
}

func TestTacticalRetreatFallsBackToPreviousStarWhenColonyLost(t *testing.T) {
	g, star := retreatGame()
	previous := g.Galaxy.Stars[1]
	near := &Star{ID: 3, Name: "Near colony", X: 20, Planets: []*Planet{retreatColony(3)}}
	g.Galaxy.Stars = append(g.Galaxy.Stars, near)
	fleet := addOrbitFleet(g, 1, star, []FleetShip{{Name: "Escape"}})
	fleet.PreviousStarID = previous.ID
	addOrbitFleet(g, 2, star, []FleetShip{{Name: "Attacker"}})

	battle := startRetreatBattle(g, star)
	escape := battle.CurrentShip()
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	require.Equal(t, near.ID, escape.RetreatDestinationStarID)
	loseColony(near)
	retreatAction(t, g, battle, BattleAction{Type: "done"})

	require.True(t, escape.Retreated)
	require.Equal(t, previous.ID, escape.RetreatDestinationStarID)
	require.NotNil(t, g.findOrbitFleet(1, previous.ID))
}

func TestTacticalRetreatCancelledWhenLostColonyLeavesNoDestination(t *testing.T) {
	for name, previousIsLostColony := range map[string]bool{
		"no previous star":            false,
		"previous star is the colony": true,
	} {
		t.Run(name, func(t *testing.T) {
			g, star := retreatGame()
			held := g.Galaxy.Stars[1]
			held.Planets = []*Planet{retreatColony(held.ID)}
			ships := []FleetShip{{Name: "Escape"}}
			fleet := addOrbitFleet(g, 1, star, ships)
			if previousIsLostColony {
				fleet.PreviousStarID = held.ID
			}
			addOrbitFleet(g, 2, star, []FleetShip{{Name: "Attacker"}})

			battle := startRetreatBattle(g, star)
			escape := battle.CurrentShip()
			retreatAction(t, g, battle, BattleAction{Type: "retreat"})
			require.Equal(t, held.ID, escape.RetreatDestinationStarID)
			loseColony(held)
			updated := retreatAction(t, g, battle, BattleAction{Type: "done"})

			require.Equal(t, TacticalBattleActive, updated.Status, "the ship stays in the battle")
			require.Equal(t, escape.ID, battle.CurrentShip().ID, "the ship acts on its activation")
			require.False(t, escape.Retreating)
			require.False(t, escape.Retreated)
			require.Zero(t, escape.RetreatDestinationStarID)
			var cancelled bool
			for _, event := range battle.Events {
				if event.Type == "retreat_cancelled" && event.ShipID == escape.ID {
					cancelled = true
				}
			}
			require.True(t, cancelled)
			require.Equal(t, ships, fleet.Ships)
			require.Nil(t, g.findOrbitFleet(1, held.ID))
		})
	}
}

func TestTacticalRetreatKeepsUnownedPreviousStarFallback(t *testing.T) {
	g, star := retreatGame()
	previous := g.Galaxy.Stars[1]
	fleet := addOrbitFleet(g, 1, star, []FleetShip{{Name: "Escape"}})
	fleet.PreviousStarID = previous.ID
	addOrbitFleet(g, 2, star, []FleetShip{{Name: "Attacker"}})
	battle := startRetreatBattle(g, star)
	escape := battle.CurrentShip()
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	require.False(t, escape.RetreatToColony)
	// A colony gained meanwhile does not redirect a valid fallback.
	g.Galaxy.Stars = append(g.Galaxy.Stars, &Star{ID: 3, Name: "New colony", X: 5, Planets: []*Planet{retreatColony(3)}})
	retreatAction(t, g, battle, BattleAction{Type: "done"})
	require.True(t, escape.Retreated)
	require.Equal(t, previous.ID, escape.RetreatDestinationStarID)
}

// --- destination with its own pending battle (scoped out: separate fleet) ---

func TestTacticalRetreatIntoPendingBattleLandsInSeparateFleet(t *testing.T) {
	g, source := retreatGame()
	destination := g.Galaxy.Stars[1]
	destination.Planets = []*Planet{retreatColony(destination.ID)}
	other := &Star{ID: 7, Name: "Other", X: -40}
	g.Galaxy.Stars = append(g.Galaxy.Stars, other)
	addOrbitFleet(g, 1, source, []FleetShip{{Name: "Escape"}})
	addOrbitFleet(g, 2, source, []FleetShip{{Name: "Raiders"}})
	busy := addOrbitFleet(g, 1, destination, []FleetShip{{Name: "Guard"}})
	busy.PreviousStarID = other.ID
	addOrbitFleet(g, 2, destination, []FleetShip{{Name: "Siege"}})
	from := startRetreatBattle(g, source)
	startRetreatBattle(g, destination)

	retreatAction(t, g, from, BattleAction{Type: "retreat"})
	require.Equal(t, TacticalBattleFinished, retreatAction(t, g, from, BattleAction{Type: "done"}).Status)

	require.Equal(t, []FleetShip{{Name: "Guard"}}, busy.Ships)
	require.Equal(t, other.ID, busy.PreviousStarID)
	var landed *Fleet
	for _, fleet := range g.Fleets {
		if fleet.Owner == 1 && fleet.StarID == destination.ID && fleet.ID != busy.ID {
			landed = fleet
		}
	}
	require.NotNil(t, landed, "retreated ships wait in a separate same-owner fleet")
	require.Equal(t, []FleetShip{{Name: "Escape"}}, landed.Ships)
	require.Equal(t, source.ID, landed.PreviousStarID)
}
