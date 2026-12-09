package game

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"ssg/model"
)

func removeColoniesFor(g *Game, owner uint) {
	for _, star := range g.Galaxy.Stars {
		for _, planet := range star.Planets {
			if planet.Owner == owner {
				planet.Owner = 0
			}
		}
	}
}

func TestEliminationRemovesPlayerFromTurns(t *testing.T) {
	g := multiPlayerGame(t, 3, 30)
	removeColoniesFor(g, 2)
	require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
	require.True(t, g.Players[1].Eliminated)
	require.Equal(t, "active", g.Status)
	require.Equal(t, []uint{1, 3}, g.TurnStatus.RequiredPlayerIDs)
	_, _, err := g.SubmitTurn(2, model.Commands{})
	require.ErrorContains(t, err, "eliminated")
	_, advanced, err := g.SubmitTurn(1, model.Commands{})
	require.NoError(t, err)
	require.False(t, advanced)
	_, advanced, err = g.SubmitTurn(3, model.Commands{})
	require.NoError(t, err)
	require.True(t, advanced)
	// Rivals appear in the visible player list only after first contact; an
	// eliminated contact stays listed.
	g.Players[0].Contacts = []model.Contact{{PlayerID: 2}}
	view, err := g.GetVisibleGameForPlayer(1)
	require.NoError(t, err)
	require.True(t, view.Players[1].Eliminated)
}

func TestColonyShipPreventsEliminationAndConquest(t *testing.T) {
	g := multiPlayerGame(t, 2, 30)
	removeColoniesFor(g, 2)
	g.Fleets = append(g.Fleets, &model.Fleet{ID: 900, Owner: 2, DestinationStarID: g.Galaxy.Stars[0].ID, TotalTurns: 100, TurnsRemaining: 100, Ships: []model.FleetShip{{Type: "colony_ship"}}})
	require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
	require.False(t, g.Players[1].Eliminated)
	require.Equal(t, "active", g.Status)
	g.Fleets = nil
	require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
	require.True(t, g.Players[1].Eliminated)
	require.Equal(t, "finished", g.Status)
	require.Equal(t, uint(1), g.WinnerID)
	require.Empty(t, g.TurnStatus.RequiredPlayerIDs)
	_, _, err := g.SubmitTurn(1, model.Commands{})
	require.ErrorContains(t, err, "finished")
	require.ErrorContains(t, g.AdvanceTurn(nil), "finished")
	view, err := g.GetVisibleGameForPlayer(2)
	require.NoError(t, err)
	require.Equal(t, "finished", view.Status)
	require.Equal(t, uint(1), view.WinnerID)
	require.Equal(t, uint(2), view.TurnsPlayed)
	data, err := g.MarshalSave()
	require.NoError(t, err)
	var restored Game
	require.NoError(t, json.Unmarshal(data, &restored))
	require.Equal(t, "finished", restored.Status)
	require.Equal(t, uint(1), restored.WinnerID)
	require.True(t, restored.Players[1].Eliminated)
}

func TestPendingBattleDefersVictoryButNotElimination(t *testing.T) {
	g := multiPlayerGame(t, 2, 30)
	removeColoniesFor(g, 2)
	g.PendingBattles = []*model.TacticalBattle{{Status: model.TacticalBattleActive}}
	g.evaluateConquest()
	require.True(t, g.Players[1].Eliminated, "no colonies and no colony ships")
	require.Equal(t, "active", g.Status, "victory waits for the pending battle")
	g.PendingBattles = nil
	g.evaluateConquest()
	require.Equal(t, "finished", g.Status)
	require.Equal(t, uint(1), g.WinnerID)
}

func TestOnePlayerGameRemainsPlayable(t *testing.T) {
	g := multiPlayerGame(t, 1, 10)
	require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
	require.Equal(t, "active", g.Status)
}

func TestEliminationWaitsForBattleResolution(t *testing.T) {
	g, star := newTacticalGame(t)
	removeColoniesFor(g, 2)
	armHumanGunboat(t, g, star)
	addOrbitFleet(g, 2, star, []model.FleetShip{{Type: "colony_ship", Name: "Civvie"}})
	battle := startTacticalBattle(t, g, star)
	g.evaluateConquest()
	require.Equal(t, "active", g.Status)
	var target *model.TacticalShip
	for _, ship := range battle.Ships {
		if ship.OwnerID == 2 {
			target = ship
		}
	}
	require.NotNil(t, target)
	for rounds := 0; rounds < 30 && battle.Status == model.TacticalBattleActive; rounds++ {
		current := battle.CurrentShip()
		require.NotNil(t, current)
		require.Equal(t, uint(1), current.OwnerID)
		if !current.HasFired {
			_, err := g.ApplyBattleAction(battle.ID, 1, model.BattleAction{Type: "fire", TargetID: target.ID})
			require.NoError(t, err)
		}
		if battle.Status == model.TacticalBattleActive {
			_, err := g.ApplyBattleAction(battle.ID, 1, model.BattleAction{Type: "done"})
			require.NoError(t, err)
		}
	}
	require.Equal(t, model.TacticalBattleFinished, battle.Status)
	require.True(t, g.Players[1].Eliminated)
	require.Equal(t, "finished", g.Status)
	require.Equal(t, uint(1), g.WinnerID)
}

func TestLegacySaveLoadsAsActive(t *testing.T) {
	g := multiPlayerGame(t, 2, 30)
	g.Status = ""
	require.NoError(t, ValidateLoadedGame(g, testResources(t)))
	HydrateLoadedGame(g, nil)
	require.Equal(t, "active", g.Status)
}

func removeFleetsOf(g *Game, owner uint) {
	for _, fleet := range append([]*model.Fleet(nil), g.Fleets...) {
		if fleet.Owner == owner {
			g.removeFleet(fleet)
		}
	}
}

func shipsLostEventOwners(g *Game) []uint {
	owners := []uint{}
	for _, event := range g.TurnEvents {
		if event.Kind == TurnEventShipsLost {
			owners = append(owners, event.Owner)
		}
	}
	return owners
}

func TestEliminationRemovesShipsInOrbitAndInTransit(t *testing.T) {
	g := multiPlayerGame(t, 3, 30)
	meet(t, g, 1, 2)
	removeColoniesFor(g, 2)
	removeFleetsOf(g, 2)
	star := emptyStarAwayFrom(t, g)
	armLeftoverGunboat(t, g, 2, star)
	transit := addOrbitFleet(g, 2, star, []model.FleetShip{{Type: "ship_design", Name: "Gunboat 2", DesignName: "Gunboat"}})
	transit.StarID = 0
	transit.DestinationStarID = getPlayerHomeworld(g, 1).ParentStar
	transit.TotalTurns, transit.TurnsRemaining = 50, 50

	submitAll(t, g, nil)
	require.True(t, playerByID(t, g, 2).Eliminated)
	requireNoShipsOf(t, g, 2)
	assert.ElementsMatch(t, []uint{1, 2}, shipsLostEventOwners(g), "the empire and those who met it are told")
	for _, event := range g.TurnEvents {
		if event.Kind == TurnEventShipsLost {
			assert.Equal(t, playerByID(t, g, 2).Name+"'s remaining ships have been lost.", event.Text)
		}
	}
	require.Equal(t, "active", g.Status)
}

func TestColonyShipInPendingBattleStillPreventsElimination(t *testing.T) {
	g, star := newTacticalGame(t)
	removeColoniesFor(g, 2)
	removeFleetsOf(g, 2)
	armHumanGunboat(t, g, star)
	addOrbitFleet(g, 2, star, []model.FleetShip{{Type: "colony_ship", Name: "Civvie"}})
	require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
	require.Len(t, g.PendingBattles, 1)
	require.False(t, g.Players[1].Eliminated)
	require.Equal(t, "active", g.Status)
}

func TestEliminationDuringPendingBattleEndsItForTheOtherSide(t *testing.T) {
	g, star := newTacticalGame(t)
	removeColoniesFor(g, 2)
	removeFleetsOf(g, 2)
	armHumanGunboat(t, g, star)
	// Player 2's last ship is an armed gunboat, so the turn starts a
	// tactical battle against the human, who acts first.
	armLeftoverGunboat(t, g, 2, star)

	require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
	require.True(t, g.Players[1].Eliminated)
	require.Empty(t, g.PendingBattles, "the battle does not stay pending")
	requireBattleAt(t, g, star)
	require.Len(t, g.BattleReports, 1)
	report := g.BattleReports[0]
	assert.Equal(t, star.ID, report.StarID)
	assert.Equal(t, uint(1), report.WinnerOwnerID)
	assert.False(t, report.Draw)
	requireNoShipsOf(t, g, 2)
	survivors := 0
	for _, fleet := range g.Fleets {
		if fleet.Owner == 1 && fleet.StarID == star.ID {
			survivors += len(fleet.Ships)
		}
	}
	assert.Equal(t, 1, survivors, "the human gunboat survives")
	assert.Equal(t, "finished", g.Status)
	assert.Equal(t, uint(1), g.WinnerID)
}

func TestEliminationDuringThreeWayBattleLetsTheOthersFightOn(t *testing.T) {
	g := multiPlayerGame(t, 3, 30)
	removeColoniesFor(g, 2)
	removeFleetsOf(g, 2)
	star := emptyStarAwayFrom(t, g)
	armLeftoverGunboat(t, g, 1, star)
	armLeftoverGunboat(t, g, 2, star)
	armLeftoverGunboat(t, g, 3, star)

	require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
	require.True(t, playerByID(t, g, 2).Eliminated)
	requireNoShipsOf(t, g, 2)
	require.Len(t, g.PendingBattles, 1)
	battle := g.PendingBattles[0]
	require.Equal(t, star.ID, battle.StarID)
	assert.ElementsMatch(t, []uint{1, 3}, battle.OwnersWithLiveShips())
	for _, ship := range battle.Ships {
		if ship.OwnerID == 2 {
			assert.True(t, ship.Destroyed)
		}
	}
	current := battle.CurrentShip()
	require.NotNil(t, current)
	require.Equal(t, uint(1), current.OwnerID)

	for i := 0; i < 1000 && battle.Status == model.TacticalBattleActive; i++ {
		_, err := g.ApplyBattleAction(battle.ID, 1, model.BattleAction{Type: "auto"})
		require.NoError(t, err)
	}
	require.Equal(t, model.TacticalBattleFinished, battle.Status)
	require.Empty(t, g.PendingBattles)
	requireNoShipsOf(t, g, 2)
	require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
}

func TestLoadingRemovesLeftoverShipsOfEliminatedEmpire(t *testing.T) {
	g, star := newTacticalGame(t)
	removeColoniesFor(g, 2)
	armHumanGunboat(t, g, star)
	armLeftoverGunboat(t, g, 2, star)
	transit := addOrbitFleet(g, 2, star, []model.FleetShip{{Type: "ship_design", Name: "Gunboat 2", DesignName: "Gunboat"}})
	transit.StarID = 0
	transit.DestinationStarID = getPlayerHomeworld(g, 1).ParentStar
	transit.TotalTurns, transit.TurnsRemaining = 50, 50
	// A save from before this rule: the empire was eliminated while its
	// gunboat was in a pending battle, and its ships stayed behind.
	battle := startTacticalBattle(t, g, star)
	require.Contains(t, battle.OwnersWithLiveShips(), uint(2))
	g.Players[1].Eliminated = true
	data, err := g.MarshalSave()
	require.NoError(t, err)

	loaded, err := loadSave(t, data)
	require.NoError(t, err)
	requireNoShipsOf(t, loaded, 2)
	require.Empty(t, loaded.PendingBattles)
	require.Len(t, loaded.BattleReports, 1)
	assert.Equal(t, uint(1), loaded.BattleReports[0].WinnerOwnerID)
	// The cleanup ended the last battle, so conquest is settled on load.
	assert.Equal(t, "finished", loaded.Status)
	assert.Equal(t, uint(1), loaded.WinnerID)
	assert.Empty(t, loaded.TurnSubmissions)
	assert.Empty(t, loaded.TurnStatus.RequiredPlayerIDs)
	require.ErrorContains(t, loaded.AdvanceTurn(emptySubsFor(loaded)), "finished")
}
