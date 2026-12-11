package game

import (
	"testing"

	. "ssg/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// driveFrigateDesign builds an unarmed catalog Frigate that differs only in drive.
func driveFrigateDesign(t *testing.T, g *Game, driveName string) ShipDesign {
	t.Helper()
	parts := g.Resources.ShipPartsCollection
	hull, err := HullSizeFromName("Frigate", parts.HullSizes)
	require.NoError(t, err)
	drive, err := DriveFromName(driveName, parts.Drives)
	require.NoError(t, err)
	return NewShipDesign(driveName+" Frigate", nil, nil, hull, drive,
		Armor{Name: "None", Multiplier: 1}, Computer{}, FuelCell{}, Shield{})
}

func tacticalShipsForDesigns(t *testing.T, g *Game, star *Star, owner *Player, designs []ShipDesign) []*TacticalShip {
	t.Helper()
	owner.ShipDesigns = append(owner.ShipDesigns, designs...)
	ships := make([]FleetShip, 0, len(designs))
	for _, d := range designs {
		ships = append(ships, fleetShipFromDesign(d))
	}
	g.Fleets = []*Fleet{
		{ID: 1, Owner: owner.ID, StarID: star.ID, Ships: ships},
		{ID: 2, Owner: g.otherPlayer(owner).ID, StarID: star.ID, Ships: []FleetShip{{Name: "Colony Ship", Type: "colony_ship"}}},
	}
	g.Players[0].IsHuman = true
	battle := g.createTacticalBattle(star.ID, g.Fleets)
	result := make([]*TacticalShip, len(designs))
	for _, ts := range battle.Ships {
		if ts.OwnerID == owner.ID {
			result[ts.ShipIndex] = ts
		}
	}
	return result
}

func (g *Game) otherPlayer(p *Player) *Player {
	for _, other := range g.Players {
		if other.ID != p.ID {
			return other
		}
	}
	return nil
}

func TestBetterDrivesNeverMakeTacticalShipsSlower(t *testing.T) {
	g, star := newTacticalGame(t)
	player := g.Players[0]
	drives := []string{"Nuclear", "Fusion", "Ion", "Interphased"}
	designs := make([]ShipDesign, len(drives))
	for i, name := range drives {
		designs[i] = driveFrigateDesign(t, g, name)
	}
	ships := tacticalShipsForDesigns(t, g, star, player, designs)

	for i := 1; i < len(ships); i++ {
		assert.GreaterOrEqual(t, ships[i].CombatSpeed, ships[i-1].CombatSpeed,
			"%s should not be slower than %s", drives[i], drives[i-1])
		assert.GreaterOrEqual(t, ships[i].Initiative, ships[i-1].Initiative,
			"%s should not act after %s", drives[i], drives[i-1])
	}
	assert.Less(t, ships[0].CombatSpeed, ships[3].CombatSpeed)
	// Battle speed follows the catalog drive value (floored at 1).
	assert.Equal(t, []int{1, 1, 2, 5}, []int{ships[0].CombatSpeed, ships[1].CombatSpeed, ships[2].CombatSpeed, ships[3].CombatSpeed})
	for _, ts := range ships {
		assert.Equal(t, int64(ts.CombatSpeed), ts.Initiative)
	}
}

func TestTransDimensionalAddsTacticalCombatSpeed(t *testing.T) {
	drives := []string{"Nuclear", "Fusion", "Interphased"}
	speeds := func(trans bool) []*TacticalShip {
		g, star := newTacticalGame(t)
		player := g.Players[0]
		if trans {
			def := raceTraitDefinitionsByID()["trans_dimensional"]
			player.Race.TraitIDs = append(player.Race.TraitIDs, def.ID)
			player.Race.Stats.CombatSpeedBonus += def.Stats.CombatSpeedBonus
		}
		designs := make([]ShipDesign, len(drives))
		for i, name := range drives {
			designs[i] = driveFrigateDesign(t, g, name)
		}
		return tacticalShipsForDesigns(t, g, star, player, designs)
	}
	plain, trans := speeds(false), speeds(true)
	require.Equal(t, int64(2), raceTraitDefinitionsByID()["trans_dimensional"].Stats.CombatSpeedBonus)
	for i := range drives {
		assert.Equal(t, plain[i].CombatSpeed+2, trans[i].CombatSpeed, drives[i])
		assert.Equal(t, plain[i].Initiative+2, trans[i].Initiative, drives[i])
	}
}

func TestTacticalCombatSpeedWithoutDrive(t *testing.T) {
	hull := HullSize{Name: "BS_1", BaseSpeed: 5}
	// No drive set at all (civilian hulls, legacy data): hull base speed.
	assert.Equal(t, int64(5), TacticalCombatSpeed(Drive{}, hull))
	// Legacy designs saved with an unnamed drive keep their stored speed.
	assert.Equal(t, int64(3), TacticalCombatSpeed(Drive{CombatSpeed: 3}, hull))
	// A real drive with combat_speed 0 is not "unset".
	assert.Equal(t, int64(1), TacticalCombatSpeed(Drive{Name: "Nuclear"}, hull))
	// Never zero, even with no hull speed.
	assert.Equal(t, int64(1), TacticalCombatSpeed(Drive{}, HullSize{}))

	g, star := newTacticalGame(t)
	g.Players[0].IsHuman = true
	g.Fleets = []*Fleet{
		{ID: 1, Owner: g.Players[0].ID, StarID: star.ID, Ships: []FleetShip{{Name: "Colony Ship", Type: "colony_ship"}}},
		{ID: 2, Owner: g.Players[1].ID, StarID: star.ID, Ships: []FleetShip{{Name: "Scout", DesignName: "missing design"}}},
	}
	battle := g.createTacticalBattle(star.ID, g.Fleets)
	for _, ts := range battle.Ships {
		assert.Equal(t, 5, ts.CombatSpeed)
	}
}

func TestFleetShipCombatSpeedMatchesTacticalBattle(t *testing.T) {
	for _, trans := range []bool{false, true} {
		g, star := newTacticalGame(t)
		player := g.Players[0]
		if trans {
			def := raceTraitDefinitionsByID()["trans_dimensional"]
			player.Race.TraitIDs = append(player.Race.TraitIDs, def.ID)
			player.Race.Stats.CombatSpeedBonus += def.Stats.CombatSpeedBonus
		}
		drives := []string{"Nuclear", "Fusion", "Ion", "Interphased"}
		designs := make([]ShipDesign, len(drives))
		for i, name := range drives {
			designs[i] = driveFrigateDesign(t, g, name)
		}
		ships := tacticalShipsForDesigns(t, g, star, player, designs)
		for i, d := range designs {
			got := g.FleetShipCombatSpeed(player, fleetShipFromDesign(d))
			assert.Equal(t, int64(ships[i].CombatSpeed), got, "%s (trans=%v)", drives[i], trans)
		}
		// Nuclear's catalog combat_speed is 0, but battle floors it at 1.
		bonus := RaceCombatSpeedBonus(player)
		assert.Equal(t, 1+bonus, g.FleetShipCombatSpeed(player, fleetShipFromDesign(designs[0])))
		assert.Equal(t, 1+bonus, g.FleetShipCombatSpeed(player, FleetShip{Drive: "Nuclear"}))
	}
}
