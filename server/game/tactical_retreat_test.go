package game

import (
	"encoding/json"
	"slices"
	"testing"

	. "ssg/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func retreatColony(starID uint) *Planet {
	return &Planet{ID: starID, ParentStar: starID, Owner: 1, Size: PlanetSizeMedium,
		Gravity: PlanetGravityNormal, Environment: PlanetEnvironmentTerran, MineralClass: PlanetMineralAbundant}
}

func retreatGame() (*Game, *Star) {
	star := &Star{ID: 1, Name: "Battle", Planets: []*Planet{retreatColony(1)}}
	rivalColony := retreatColony(90)
	rivalColony.Owner = 2
	return &Game{
		Players: []*Player{{ID: 1, IsHuman: true}, {ID: 2, IsHuman: true}},
		Galaxy: Galaxy{Stars: []*Star{
			star,
			{ID: 2, Name: "Previous", X: 15},
			// Player 2 keeps a distant colony so loading a save does not
			// eliminate it.
			{ID: 90, Name: "Rival home", X: 1000, Y: 1000, Planets: []*Planet{rivalColony}},
		}},
	}, star
}

// Start a battle directly to exercise retreat with controlled ship stats.
func startRetreatBattle(g *Game, star *Star) *TacticalBattle {
	fleets := slices.DeleteFunc(slices.Clone(g.Fleets), func(fleet *Fleet) bool {
		return fleet.StarID != star.ID
	})
	return g.createTacticalBattle(star.ID, fleets)
}

func retreatAction(t *testing.T, g *Game, battle *TacticalBattle, action BattleAction) *TacticalBattle {
	t.Helper()
	ship := battle.CurrentShip()
	require.NotNil(t, ship)
	action.ShipID = ship.ID
	updated, err := g.ApplyBattleAction(battle.ID, ship.OwnerID, action)
	require.NoError(t, err)
	return updated
}

func retreatSaveRoundTrip(t *testing.T, g *Game) *Game {
	t.Helper()
	data, err := g.MarshalSave()
	require.NoError(t, err)
	var loaded Game
	require.NoError(t, json.Unmarshal(data, &loaded))
	require.NoError(t, ValidateLoadedGame(&loaded, nil))
	HydrateLoadedGame(&loaded, nil)
	return &loaded
}

func TestTacticalRetreatReconcilesMixedOutcomes(t *testing.T) {
	stubMissileRoll(t, 0)
	g, star := retreatGame()
	near := &Star{ID: 3, Name: "Near colony", X: 30, Y: 40, Planets: []*Planet{retreatColony(3)}}
	far := &Star{ID: 4, Name: "Far colony", X: 55, Planets: []*Planet{retreatColony(4)}}
	tied := &Star{ID: 5, Name: "Tied colony", X: 50, Planets: []*Planet{retreatColony(5)}}
	g.Galaxy.Stars = append(g.Galaxy.Stars, far, tied, near)
	escape := FleetShip{Name: "Escape", Type: "colony_ship", FuelCell: "Nuclear", FuelRangeParsecs: 4}
	doomed := FleetShip{Name: "Doomed"}
	guard := FleetShip{Name: "Guard"}
	reserve := FleetShip{Name: "Reserve"}
	fleet := addOrbitFleet(g, 1, star, []FleetShip{escape, doomed, guard})
	fleetID := fleet.ID
	orbitID := addOrbitFleet(g, 1, near, []FleetShip{reserve}).ID
	enemyFleetID := addOrbitFleet(g, 2, star, []FleetShip{{Name: "Enemy"}}).ID

	battle := startRetreatBattle(g, star)
	evacuating, target, defender, enemy := battle.Ships[0], battle.Ships[1], battle.Ships[2], battle.Ships[3]
	for _, ship := range []*TacticalShip{defender, enemy} {
		ship.Missiles = []MissileRack{{Name: "Test missile", Damage: 20, AmmoLeft: 1, AmmoMax: 1}}
	}
	retreatAction(t, g, battle, BattleAction{Type: "move", X: 1, Y: 1})
	_, err := g.ApplyBattleAction(battle.ID, 1, BattleAction{Type: "retreat", ShipID: target.ID})
	require.ErrorContains(t, err, "not the acting ship")
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	require.Same(t, evacuating, battle.ShipAt(1, 1))
	require.Same(t, target, battle.CurrentShip())
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	retreatAction(t, g, battle, BattleAction{Type: "done"})

	g = retreatSaveRoundTrip(t, g)
	battle = g.PendingBattles[0]
	retreatAction(t, g, battle, BattleAction{Type: "fire", TargetID: target.ID})
	require.True(t, battle.ShipByID(target.ID).Destroyed, "a ship waiting to retreat can be killed")
	retreatAction(t, g, battle, BattleAction{Type: "done"})
	require.Equal(t, defender.ID, battle.CurrentShip().ID)
	require.Nil(t, battle.ShipAt(1, 1), "the ship left from an interior square at its next activation")
	_, err = g.ApplyBattleAction(battle.ID, 1, BattleAction{Type: "fire", TargetID: evacuating.ID})
	require.ErrorContains(t, err, "not a living ship")
	departure := battle.Events[len(battle.Events)-2]
	require.Equal(t, "retreated", departure.Type)
	require.Equal(t, evacuating.ID, departure.ShipID)
	// Persist a departure that already happened while other ships still fight.
	g = retreatSaveRoundTrip(t, g)
	battle = g.PendingBattles[0]
	finished := retreatAction(t, g, battle, BattleAction{Type: "fire", TargetID: enemy.ID})
	require.Equal(t, TacticalBattleFinished, finished.Status)
	require.Equal(t, uint(1), finished.WinnerOwnerID)
	remaining, err := g.getFleet(fleetID)
	require.NoError(t, err)
	require.Equal(t, []FleetShip{guard}, remaining.Ships)
	orbit, err := g.getFleet(orbitID)
	require.NoError(t, err)
	require.Equal(t, []FleetShip{reserve, escape}, orbit.Ships)
	require.Equal(t, near.ID, orbit.StarID)
	_, err = g.getFleet(enemyFleetID)
	require.Error(t, err)
	require.ElementsMatch(t, []uint{fleetID, orbitID}, g.Players[0].Fleets)
	require.Empty(t, g.PendingBattles)
	require.Len(t, g.BattleReports, 1)
	require.Equal(t, 1, g.BattleReports[0].Sides[0].DestroyedCount)
	require.ElementsMatch(t, []FleetShip{escape, guard}, g.BattleReports[0].Sides[0].SurvivingShips)
}

func TestTacticalRetreatUsesPreviousStarAfterMergedArrivalAndSave(t *testing.T) {
	g, star := retreatGame()
	orbitID := addOrbitFleet(g, 1, star, []FleetShip{{Name: "Guard"}}).ID
	previous := g.Galaxy.Stars[1]
	arrival := addOrbitFleet(g, 1, previous, []FleetShip{{Name: "Arrival"}})
	// An older in-transit save stores its departure star in star_id.
	arrival.DestinationStarID = star.ID
	arrival.TotalTurns, arrival.TurnsRemaining = 1, 1
	addOrbitFleet(g, 2, star, []FleetShip{{Name: "Blockade"}})
	g = retreatSaveRoundTrip(t, g)
	g.advanceFleetMovements()
	orbit, err := g.getFleet(orbitID)
	require.NoError(t, err)
	require.Len(t, orbit.Ships, 2)
	g = retreatSaveRoundTrip(t, g)
	battle := startRetreatBattle(g, star)
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	finished := retreatAction(t, g, battle, BattleAction{Type: "done"})
	require.Equal(t, TacticalBattleFinished, finished.Status)
	require.Equal(t, uint(2), finished.WinnerOwnerID)
	atPrevious := g.findOrbitFleet(1, previous.ID)
	require.NotNil(t, atPrevious)
	require.Equal(t, []FleetShip{{Name: "Guard"}, {Name: "Arrival"}}, atPrevious.Ships)
	require.EqualValues(t, previous.X, atPrevious.X)
	require.Equal(t, []uint{atPrevious.ID}, g.Players[0].Fleets)
	require.Nil(t, g.findOrbitFleet(1, star.ID))
}

func TestTacticalRetreatUnavailableInLegacyBattleWithoutDestination(t *testing.T) {
	g, star := retreatGame()
	addOrbitFleet(g, 1, star, []FleetShip{{Name: "Defender"}})
	addOrbitFleet(g, 2, star, []FleetShip{{Name: "Attacker"}})
	startRetreatBattle(g, star)
	g = retreatSaveRoundTrip(t, g)
	battle := g.PendingBattles[0]
	before, err := g.GetTacticalBattle(battle.ID, 1)
	require.NoError(t, err)
	updated, err := g.ApplyBattleAction(battle.ID, 1, BattleAction{Type: "retreat"})
	require.ErrorContains(t, err, "no other owned colony or previous star")
	assert.Equal(t, before, updated)
	assert.Equal(t, "Defender", battle.CurrentShip().Name)
	retreatAction(t, g, battle, BattleAction{Type: "done"})
	assert.Equal(t, "Attacker", battle.CurrentShip().Name)
}

func TestTacticalRetreatPreservesArrivalsAtAnotherPendingBattle(t *testing.T) {
	stubMissileRoll(t, 0)
	g, source := retreatGame()
	destination := g.Galaxy.Stars[1]
	destination.Planets = []*Planet{retreatColony(destination.ID)}
	escape := FleetShip{Name: "Escape"}
	guard := FleetShip{Name: "Guard"}
	addOrbitFleet(g, 1, source, []FleetShip{escape})
	addOrbitFleet(g, 2, source, []FleetShip{{Name: "Raiders"}})
	busyFleet := addOrbitFleet(g, 1, destination, []FleetShip{guard})
	addOrbitFleet(g, 2, destination, []FleetShip{{Name: "Siege"}})

	from := startRetreatBattle(g, source)
	to := startRetreatBattle(g, destination)
	require.Len(t, g.PendingBattles, 2)
	require.Equal(t, source.ID, from.StarID)
	require.Equal(t, destination.ID, to.StarID)
	escapeID := from.CurrentShip().ID

	retreatAction(t, g, from, BattleAction{Type: "retreat"})
	finished := retreatAction(t, g, from, BattleAction{Type: "done"})
	require.Equal(t, TacticalBattleFinished, finished.Status)
	require.Equal(t, []FleetShip{guard}, busyFleet.Ships, "the pending battle's source fleet keeps its original roster")
	require.NotContains(t, marshalRetreatShip(t, finished.ShipByID(escapeID)), "retreat_destination_star_id",
		"the opponent's finishing action response must omit the destination")

	sieger := to.Ships[1]
	to.CurrentShip().Missiles = []MissileRack{{Name: "Test missile", Damage: 20, AmmoLeft: 1, AmmoMax: 1}}
	require.Equal(t, TacticalBattleFinished, retreatAction(t, g, to, BattleAction{Type: "fire", TargetID: sieger.ID}).Status)
	var shipsInOrbit []FleetShip
	for _, fleet := range g.Fleets {
		if fleet.Owner == 1 && fleet.StarID == destination.ID {
			shipsInOrbit = append(shipsInOrbit, fleet.Ships...)
		}
	}
	require.ElementsMatch(t, []FleetShip{escape, guard}, shipsInOrbit)
}

func TestTacticalRetreatDestinationIsPrivate(t *testing.T) {
	g, star := retreatGame()
	destination := g.Galaxy.Stars[1]
	destination.Planets = []*Planet{retreatColony(destination.ID)}
	addOrbitFleet(g, 1, star, []FleetShip{{Name: "Escape"}})
	addOrbitFleet(g, 2, star, []FleetShip{{Name: "Attacker"}})
	battle := startRetreatBattle(g, star)
	shipID := battle.CurrentShip().ID
	own, err := g.GetTacticalBattle(battle.ID, 1)
	require.NoError(t, err)

	queued := retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	for _, ship := range []*TacticalShip{own.ShipByID(shipID), queued.ShipByID(shipID)} {
		require.EqualValues(t, destination.ID, marshalRetreatShip(t, ship)["retreat_destination_star_id"])
	}
	opponent, err := g.GetTacticalBattle(battle.ID, 2)
	require.NoError(t, err)
	visible, err := g.GetVisibleGameForPlayer(2)
	require.NoError(t, err)
	require.Len(t, visible.PendingBattles, 1)
	for _, view := range []*TacticalBattle{opponent, visible.PendingBattles[0]} {
		wire := marshalRetreatShip(t, view.ShipByID(shipID))
		require.Equal(t, true, wire["retreating"])
		require.NotContains(t, wire, "retreat_destination_star_id")
		require.NotContains(t, wire, "retreat_to_colony")
	}
}

func marshalRetreatShip(t *testing.T, ship *TacticalShip) map[string]any {
	t.Helper()
	data, err := json.Marshal(ship)
	require.NoError(t, err)
	var wire map[string]any
	require.NoError(t, json.Unmarshal(data, &wire))
	return wire
}

func TestTacticalRetreatQueuedWhenBattleEndsStaysInOrbit(t *testing.T) {
	stubMissileRoll(t, 0)
	g, star := retreatGame()
	destination := g.Galaxy.Stars[1]
	destination.Planets = []*Planet{retreatColony(destination.ID)}
	ships := []FleetShip{{Name: "Escape"}, {Name: "Guard"}}
	fleet := addOrbitFleet(g, 1, star, ships)
	addOrbitFleet(g, 2, star, []FleetShip{{Name: "Attacker"}})
	battle := startRetreatBattle(g, star)
	escapeID := battle.CurrentShip().ID
	retreatAction(t, g, battle, BattleAction{Type: "retreat"})
	battle.CurrentShip().Missiles = []MissileRack{{Name: "Test missile", Damage: 20, AmmoLeft: 1, AmmoMax: 1}}
	finished := retreatAction(t, g, battle, BattleAction{Type: "fire", TargetID: battle.Ships[2].ID})
	require.Equal(t, TacticalBattleFinished, finished.Status)
	require.NotContains(t, marshalRetreatShip(t, finished.ShipByID(escapeID)), "retreating")
	require.Equal(t, ships, fleet.Ships)
	require.Nil(t, g.findOrbitFleet(1, destination.ID))
}
