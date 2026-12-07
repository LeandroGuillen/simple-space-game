package game

import (
	"testing"

	. "ssg/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newBattleGame(t *testing.T) *Game {
	t.Helper()
	resources, err := NewResourceManager()
	require.NoError(t, err)
	g, err := NewGame(resources, NewGameOptions{
		PlayerName:  "Ada",
		PlayerColor: DefaultPlayerColor(),
		NumStars:    8,
		Race:        DefaultRace("Human"),
		NumPlayers:  2,
	})
	require.NoError(t, err)
	// These tests cover the instant auto-resolve path, which only applies to
	// battles with no human participant.
	g.Players[0].IsHuman = false
	return g
}

func contestedStar(g *Game) *Star {
	for _, star := range g.Galaxy.Stars {
		busy := false
		for _, planet := range star.Planets {
			if planet.Owner != 0 {
				busy = true
				break
			}
		}
		if !busy {
			return star
		}
	}
	return g.Galaxy.Stars[len(g.Galaxy.Stars)-1]
}

func addOrbitFleet(g *Game, ownerID uint, star *Star, ships []FleetShip) *Fleet {
	fleet, err := g.newFleetAtStar(ownerID, star.ID, ships)
	if err != nil {
		panic(err)
	}
	return fleet
}

func TestRunBattleTargetsLivingEnemies(t *testing.T) {
	newShip := func(owner uint, beamDamage int64, missileAmmo int) *battleShip {
		ship := NewEmptyBattleShip("Test ship")
		ship.CurrentStructureHP = 1
		ship.Computer.BeamAttackBonus = 1000
		ship.MissileEvasion = -1000
		if beamDamage > 0 {
			ship.Beams = []Beam{NewBasicBeam(beamDamage)}
		}
		bs := &battleShip{ownerID: owner, ship: &ship}
		if missileAmmo > 0 {
			bs.missiles = newMissileRacks([]Missile{{Damage: 1, Ammo: missileAmmo}})
		}
		return bs
	}

	for _, name := range []string{"beams", "missiles", "mixed"} {
		t.Run(name, func(t *testing.T) {
			const seeds = 1000
			var roundOneWins, undamaged, expectedAmmo, defendersDestroyed int
			for seed := int64(0); seed < seeds; seed++ {
				SetRandomSeed(seed)
				first, second := newShip(1, 1, 0), newShip(1, 1, 0)
				switch name {
				case "missiles":
					first, second = newShip(1, 0, 1), newShip(1, 0, 1)
				case "mixed":
					first, second = newShip(1, 1, 1), newShip(1, 0, 1)
				}
				defender1, defender2 := newShip(2, 1, 0), newShip(2, 1, 0)
				sides := []*battleSide{
					{ownerID: 1, ships: []*battleShip{first, second}},
					{ownerID: 2, ships: []*battleShip{defender1, defender2}},
				}
				rounds, winner, draw := (&Game{}).runBattle(sides, battleArmedOwners(sides))
				if rounds == 1 && winner == 1 && !draw {
					roundOneWins++
				}
				if shipAlive(first.ship) && shipAlive(second.ship) {
					undamaged++
				}
				if !shipAlive(defender1.ship) && !shipAlive(defender2.ship) {
					defendersDestroyed++
				}
				if !missilesLoaded(first.missiles) && missilesLoaded(second.missiles) == (name == "mixed") {
					expectedAmmo++
				}
			}
			assert.Equal(t, seeds, roundOneWins, "round-one attacker wins")
			assert.Equal(t, seeds, undamaged, "battles without defender damage")
			assert.Equal(t, seeds, defendersDestroyed, "battles with both defenders destroyed")
			assert.Equal(t, seeds, expectedAmmo, "battles with expected ammo use")
		})
	}
}

func TestResolveStarBattlesIgnoresSingleOwnerStars(t *testing.T) {
	g := newBattleGame(t)
	star := contestedStar(g)
	addOrbitFleet(g, 1, star, []FleetShip{{Type: "colony_ship", Name: "CS"}})
	reports := g.resolveStarBattles()
	assert.Empty(t, reports)
	assert.Len(t, g.Fleets, 1)
}

func TestUnarmedFleetEncounterThroughTurnAndReload(t *testing.T) {
	for name, human := range battleModes {
		t.Run(name, func(t *testing.T) {
			g, star := newTacticalGame(t)
			g.Players[0].IsHuman = human
			arrivingFleet(g, 1, star.ID)
			orbitingFleet(g, 2, star.ID)

			require.NoError(t, g.AdvanceTurn(emptySubsFor(g)))
			assert.ElementsMatch(t, []uint{1, 2}, firstContactEventOwners(g))
			assert.Equal(t, map[uint]bool{2: false}, warsJSON(t, g.Players[0]))
			assert.Equal(t, map[uint]bool{1: false}, warsJSON(t, g.Players[1]))
			assert.Empty(t, warEvents(g))
			assert.Empty(t, g.BattleReports)
			for _, event := range g.TurnEvents {
				assert.NotEqual(t, "battle", event.Kind)
			}
			require.Empty(t, g.PendingBattles)
			require.Len(t, g.Fleets, 2)
			for _, fleet := range g.Fleets {
				assert.Equal(t, star.ID, fleet.StarID)
				assert.Len(t, fleet.Ships, 1)
			}

			data, err := g.MarshalSave()
			require.NoError(t, err)
			loaded, err := loadSave(t, data)
			require.NoError(t, err)
			assert.Equal(t, g.CurrentTurn, loaded.CurrentTurn)
			assert.Equal(t, g.Fleets, loaded.Fleets)
			assert.Equal(t, g.TurnEvents, loaded.TurnEvents)
			assert.Equal(t, g.BattleReports, loaded.BattleReports)
			assert.Equal(t, g.PendingBattles, loaded.PendingBattles)
			for i, player := range g.Players {
				assert.Equal(t, player.Contacts, loaded.Players[i].Contacts)
			}
		})
	}
}

func TestResolveStarBattlesArmedFleetDestroysCivilians(t *testing.T) {
	SetRandomSeed(7)
	g := newBattleGame(t)
	star := contestedStar(g)

	attacker, err := g.getPlayer(1)
	require.NoError(t, err)
	armedDesign := NewShipDesign(
		"Gunboat",
		NewMultipleBasicBeams(4, 50),
		nil,
		HullSize{Name: "BS_1", SizeRating: 5, Space: 250, Marines: 20, BaseSpeed: 5, BaseHP: 50, ComputerHP: 7, DriveHP: 15, ShieldHP: 8},
		Drive{}, Armor{Multiplier: 1}, Computer{BeamAttackBonus: 80}, FuelCell{}, Shield{},
	)
	attacker.ShipDesigns = append(attacker.ShipDesigns, armedDesign)

	addOrbitFleet(g, 1, star, []FleetShip{{Type: "ship_design", Name: "Gunboat", DesignName: "Gunboat"}})
	addOrbitFleet(g, 2, star, []FleetShip{{Type: "colony_ship", Name: "Civvie"}})

	reports := g.resolveStarBattles()
	require.Len(t, reports, 1)
	report := reports[0]
	assert.False(t, report.Draw)
	assert.Equal(t, uint(1), report.WinnerOwnerID)
	require.Len(t, report.Sides, 2)
	for _, side := range report.Sides {
		if side.OwnerID == 2 {
			assert.Empty(t, side.SurvivingShips)
			assert.Equal(t, 1, side.DestroyedCount)
		} else {
			assert.Len(t, side.SurvivingShips, 1)
		}
	}

	// Loser fleet pruned, winner fleet retained.
	owners := map[uint]int{}
	for _, fleet := range g.Fleets {
		owners[fleet.Owner] += len(fleet.Ships)
	}
	assert.Equal(t, 1, owners[1])
	assert.Equal(t, 0, owners[2])
}

func TestResolveStarBattlesAppendsReportsToGame(t *testing.T) {
	g := newBattleGame(t)
	star := contestedStar(g)
	armHumanGunboat(t, g, star)
	addOrbitFleet(g, 2, star, []FleetShip{{Type: "colony_ship", Name: "B"}})

	g.resolveStarBattles()
	require.Len(t, g.BattleReports, 1)
	assert.Equal(t, uint(1), g.BattleReports[0].ID)

	// IDs are stable and monotonic across subsequent encounters.
	addOrbitFleet(g, 2, star, []FleetShip{{Type: "colony_ship", Name: "C"}})
	g.resolveStarBattles()
	require.GreaterOrEqual(t, len(g.BattleReports), 2)
	assert.Greater(t, g.BattleReports[len(g.BattleReports)-1].ID, g.BattleReports[0].ID)
}
