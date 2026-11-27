package game

import (
	"encoding/json"
	"testing"

	. "ssg/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArmorlessHullSurvivesCombatAfterReload(t *testing.T) {
	g, star := newTacticalGame(t)
	player := g.Players[0]
	player.ResearchedTechs = append(player.ResearchedTechs, "Laser Cannon")
	g.hydratePlayerAvailability(player)
	def := ShipDesignsDef{
		Name: "Bare Frigate", HullSize: "Frigate", Drive: "Nuclear", Armor: "None",
		Computer: "None", FuelCell: "Standard", Shield: "None", Beam: "Laser",
	}
	require.NoError(t, g.CreateShipDesignFromDef(player.ID, def))
	g.Fleets = []*Fleet{
		{ID: 1, Owner: player.ID, StarID: star.ID, Ships: []FleetShip{fleetShipFromDesign(player.ShipDesigns[0])}},
		{ID: 2, Owner: g.Players[1].ID, StarID: star.ID, Ships: []FleetShip{{Name: "Colony Ship", Type: "colony_ship"}}},
	}
	saved, err := g.MarshalSave()
	require.NoError(t, err)

	t.Run("auto-resolve", func(t *testing.T) {
		var loaded Game
		require.NoError(t, json.Unmarshal(saved, &loaded))
		resources := testResources(t)
		require.NoError(t, ValidateLoadedGame(&loaded, resources))
		HydrateLoadedGame(&loaded, resources)
		SetRandomSeed(1)
		report := loaded.resolveBattle(star.ID, loaded.Fleets)
		assert.Greater(t, report.Rounds, 1)
		assert.Equal(t, player.ID, report.WinnerOwnerID)
		assert.Len(t, report.Sides[0].SurvivingShips, 1)
		assert.Equal(t, 1, report.Sides[1].DestroyedCount)
	})

	t.Run("tactical", func(t *testing.T) {
		ship := materializeBattleShip(g, player, g.Fleets[0].Ships[0])
		battle := g.createTacticalBattle(star.ID, g.Fleets)
		frigate := battle.ShipByID(1)
		assert.Equal(t, ship.ShipStatus, frigate.ShipStatus)
		assert.Zero(t, frigate.MaxArmorHP)
		require.Positive(t, ship.BaseHP)
		require.Equal(t, ship.BaseHP, frigate.CurrentStructureHP)
		require.Equal(t, frigate, battle.CurrentShip())
		colony := battle.ShipByID(2)
		colony.X, colony.Y = frigate.X+1, frigate.Y
		SetRandomSeed(2)
		_, err := g.ApplyBattleAction(battle.ID, player.ID, BattleAction{Type: "fire", ShipID: frigate.ID, TargetID: colony.ID})
		require.NoError(t, err)
		assert.Less(t, colony.CurrentStructureHP, colony.MaxStructureHP)
		applyTacticalDamage(frigate, 1)
		assert.Equal(t, ship.BaseHP-1, frigate.CurrentStructureHP)
		assert.False(t, frigate.Destroyed)
	})

	def.Name, def.Armor = "Titanium Frigate", "Titanium"
	require.NoError(t, g.CreateShipDesignFromDef(player.ID, def))
	armored := NewShip(def.Name, player.ShipDesigns[1])
	assert.Equal(t, armored.BaseHP, armored.MaxArmorHP)
	assert.Equal(t, armored.BaseHP, armored.MaxStructureHP)
}

func TestHydrateLegacyArmorlessTacticalBattle(t *testing.T) {
	g, star := newTacticalGame(t)
	player := g.Players[0]
	player.ResearchedTechs = append(player.ResearchedTechs, "Laser Cannon")
	g.hydratePlayerAvailability(player)
	require.NoError(t, g.CreateShipDesignFromDef(player.ID, ShipDesignsDef{
		Name: "Bare Frigate", HullSize: "Frigate", Drive: "Nuclear", Armor: "None",
		Computer: "None", FuelCell: "Standard", Shield: "None", Beam: "Laser",
	}))
	design := player.ShipDesigns[0]
	frigate := fleetShipFromDesign(design)
	g.Fleets = []*Fleet{
		{ID: 1, Owner: player.ID, StarID: star.ID, Ships: []FleetShip{frigate, frigate, frigate}},
		{ID: 2, Owner: g.Players[1].ID, StarID: star.ID, Ships: []FleetShip{{Name: "Colony Ship", Type: "colony_ship"}}},
	}
	battle := g.createTacticalBattle(star.ID, g.Fleets)
	legacy, destroyed, damaged, colony := battle.ShipByID(1), battle.ShipByID(2), battle.ShipByID(3), battle.ShipByID(4)
	// v0.27.0 serialized a zero structure maximum even before the ship took a hit.
	legacy.MaxStructureHP, legacy.CurrentStructureHP = 0, 0
	destroyed.MaxStructureHP, destroyed.CurrentStructureHP, destroyed.Destroyed = 0, 0, true
	damaged.MaxStructureHP, damaged.CurrentStructureHP = design.BaseHP, design.BaseHP-1
	colony.X, colony.Y = legacy.X+1, legacy.Y
	saved, err := g.MarshalSave()
	require.NoError(t, err)

	var loaded Game
	require.NoError(t, json.Unmarshal(saved, &loaded))
	resources := testResources(t)
	require.NoError(t, ValidateLoadedGame(&loaded, resources))
	HydrateLoadedGame(&loaded, resources)
	require.Len(t, loaded.PendingBattles, 1)
	restored := loaded.PendingBattles[0]
	repaired := restored.ShipByID(legacy.ID)
	expected := *legacy
	expected.MaxStructureHP, expected.CurrentStructureHP = design.BaseHP, design.BaseHP
	assert.Equal(t, &expected, repaired)
	assert.Equal(t, destroyed, restored.ShipByID(destroyed.ID))
	assert.Equal(t, damaged, restored.ShipByID(damaged.ID))
	assert.Equal(t, colony.ShipStatus, restored.ShipByID(colony.ID).ShipStatus)
	require.Equal(t, repaired, restored.CurrentShip())

	applyTacticalDamage(repaired, 1)
	require.Equal(t, design.BaseHP-1, repaired.CurrentStructureHP)
	SetRandomSeed(2)
	_, err = loaded.ApplyBattleAction(restored.ID, player.ID, BattleAction{Type: "fire", ShipID: repaired.ID, TargetID: colony.ID})
	require.NoError(t, err)
	assert.Less(t, restored.ShipByID(colony.ID).CurrentStructureHP, colony.CurrentStructureHP)
}
