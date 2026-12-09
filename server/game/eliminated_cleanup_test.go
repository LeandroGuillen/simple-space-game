package game

import (
	"testing"

	. "ssg/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// threeWayRetreatGame sets up an unarmed three-sided battle at star 1. Player
// 2 has no colonies, so it is eliminated mid-battle. Its fleet has the highest
// ID, so on the old allocator a later fleet reused that ID.
func threeWayRetreatGame(t *testing.T) (*Game, *TacticalBattle, *Star) {
	t.Helper()
	g, star := retreatGame()
	g.Status = "active"
	removeColoniesFor(g, 2)
	g.Players = append(g.Players, &Player{ID: 3, IsHuman: true})
	refuge := &Star{ID: 3, Name: "Refuge", X: 30, Planets: []*Planet{retreatColony(3)}}
	rivalHome := retreatColony(4)
	rivalHome.Owner = 3
	g.Galaxy.Stars = append(g.Galaxy.Stars, refuge, &Star{ID: 4, Name: "Third home", X: 900, Planets: []*Planet{rivalHome}})
	addOrbitFleet(g, 1, star, []FleetShip{{Name: "Runner"}, {Name: "Guard"}})
	addOrbitFleet(g, 3, star, []FleetShip{{Name: "Third"}})
	doomed := addOrbitFleet(g, 2, star, []FleetShip{{Name: "Doomed"}})
	require.Equal(t, uint(3), doomed.ID)
	battle := startRetreatBattle(g, star)
	require.Equal(t, TacticalBattleActive, battle.Status)
	return g, battle, refuge
}

func tacticalShipNamed(t *testing.T, b *TacticalBattle, name string) *TacticalShip {
	t.Helper()
	for _, ship := range b.Ships {
		if ship.Name == name {
			return ship
		}
	}
	t.Fatalf("no tactical ship %q", name)
	return nil
}

func destroyedEventFor(b *TacticalBattle, shipID uint) bool {
	for _, event := range b.Events {
		if event.Type == "destroyed" && event.ShipID == shipID {
			return true
		}
	}
	return false
}

func TestRetreatFleetSurvivesEliminatedEmpireFleetIDInThreeWayBattle(t *testing.T) {
	g, battle, refuge := threeWayRetreatGame(t)
	runner := tacticalShipNamed(t, battle, "Runner")
	runner.Retreated = true
	runner.RetreatDestinationStarID = refuge.ID

	g.evaluateConquest()
	require.True(t, g.Players[1].Eliminated)
	requireNoShipsOf(t, g, 2)
	require.Equal(t, TacticalBattleActive, battle.Status, "players 1 and 3 fight on")

	tacticalShipNamed(t, battle, "Third").Destroyed = true
	require.True(t, g.checkTacticalBattleEnd(battle))
	require.Equal(t, uint(1), battle.WinnerOwnerID)

	landed := g.findOrbitFleet(1, refuge.ID)
	require.NotNil(t, landed, "the retreated ship is not lost")
	assert.Equal(t, []FleetShip{{Name: "Runner"}}, landed.Ships)
	assert.NotEqual(t, uint(3), landed.ID, "the eliminated fleet's ID is not reused")
	assert.Contains(t, g.Players[0].Fleets, landed.ID)
	requireNoShipsOf(t, g, 2)
	report := g.BattleReports[len(g.BattleReports)-1]
	for _, side := range report.Sides {
		if side.OwnerID == 2 {
			assert.Equal(t, []FleetShip{{Name: "Doomed"}}, side.OriginalShips)
		}
	}
}

func TestEliminationSkipsDestroyedEventForRetreatedShip(t *testing.T) {
	g, battle, _ := threeWayRetreatGame(t)
	doomed := tacticalShipNamed(t, battle, "Doomed")
	doomed.Retreated = true
	doomed.RetreatDestinationStarID = 2
	guard := tacticalShipNamed(t, battle, "Guard")

	g.evaluateConquest()
	require.True(t, g.Players[1].Eliminated)
	assert.True(t, doomed.Destroyed)
	assert.False(t, doomed.Retreated)
	assert.False(t, destroyedEventFor(battle, doomed.ID), "a ship that already left the fight is not destroyed in it")
	require.Equal(t, TacticalBattleActive, battle.Status)

	// A ship still fighting does get the destroyed event.
	guard.Destroyed = true
	runner := tacticalShipNamed(t, battle, "Runner")
	runner.Destroyed = true
	require.True(t, g.checkTacticalBattleEnd(battle))
	assert.False(t, destroyedEventFor(battle, doomed.ID))
	requireNoShipsOf(t, g, 2)
	assert.Nil(t, g.findOrbitFleet(2, 2), "the retreated ship does not land")
}

func TestEliminationDuringBattleEndStillEliminatesInvaderInSamePass(t *testing.T) {
	g, battle, _ := threeWayRetreatGame(t)
	star := g.Galaxy.Stars[0]
	removeColoniesFor(g, 3)
	// Player 3's only hope is an invasion of player 1's colony here, waiting
	// on this battle. Its fleet carries no marines, so the landing does
	// nothing once the battle ends.
	third, err := g.getFleet(2)
	require.NoError(t, err)
	require.Equal(t, uint(3), third.Owner)
	g.PostponedInvasions = []PendingInvasion{{OwnerID: 3, FleetID: third.ID, TargetPlanetID: star.Planets[0].ID}}
	// Player 1 is out of this battle; only players 2 and 3 still fight.
	tacticalShipNamed(t, battle, "Runner").Destroyed = true
	tacticalShipNamed(t, battle, "Guard").Destroyed = true

	g.evaluateConquest()
	require.True(t, g.Players[1].Eliminated)
	require.Equal(t, TacticalBattleFinished, battle.Status, "removing player 2 ends the battle")
	assert.Empty(t, g.PostponedInvasions)
	assert.True(t, g.Players[2].Eliminated, "with the invasion gone, player 3 has nothing left")
	assert.Equal(t, "finished", g.Status)
	assert.Equal(t, uint(1), g.WinnerID)
}

func TestPostponedInvasionKeepsOwnerAlive(t *testing.T) {
	g, battle, _ := threeWayRetreatGame(t)
	star := g.Galaxy.Stars[0]
	removeColoniesFor(g, 3)
	// Player 2 now has a colony, so only player 3 is at stake.
	rivalHome := retreatColony(99)
	rivalHome.Owner = 2
	g.Galaxy.Stars = append(g.Galaxy.Stars, &Star{ID: 99, X: 2000, Planets: []*Planet{rivalHome}})
	g.PostponedInvasions = []PendingInvasion{{OwnerID: 3, FleetID: 2, TargetPlanetID: star.Planets[0].ID}}

	g.evaluateConquest()
	assert.False(t, g.Players[2].Eliminated, "a postponed invasion waiting on a battle keeps its owner alive")
	assert.Equal(t, TacticalBattleActive, battle.Status)
	assert.Len(t, g.PostponedInvasions, 1)
	assert.Equal(t, "active", g.Status)
}
