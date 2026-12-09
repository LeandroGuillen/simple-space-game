package game

import (
	"fmt"

	"ssg/model"
)

// TurnEventShipsLost is the turn-report kind recorded when an eliminated
// empire's remaining ships are removed from the game.
const TurnEventShipsLost = "ships_lost"

// evaluateConquest runs only after turn outcomes settle. An empire with no
// colonies and no colony ships is eliminated at once, even while tactical
// battles are pending: its remaining ships are removed (including from those
// battles). A colony ship still in a pending battle keeps its owner alive, and
// so does a postponed invasion waiting on a pending battle, since either can
// still found or capture a colony. Victory itself waits for every pending
// battle. One-slot games remain a sandbox until the player is eliminated;
// otherwise they would be won after their first turn.
func (g *Game) evaluateConquest() {
	if g.Status != "active" {
		return
	}
	// Removing ships can finish a battle, which can release or cancel a
	// postponed invasion or lose a colony ship. Recount survival after each
	// elimination pass until nothing changes.
	for g.eliminateDefeatedEmpires() {
	}
	if g.hasActiveTacticalBattle() {
		return
	}
	colonies := g.colonyCounts()
	var remaining uint
	count := 0
	for _, player := range g.Players {
		if player == nil || player.Eliminated {
			continue
		}
		remaining = player.ID
		count++
	}
	if count == 0 || (count == 1 && len(g.Players) > 1 && colonies[remaining] > 0) {
		g.Status = "finished"
		g.WinnerID = remaining
		g.TurnSubmissions = make(map[uint]model.Commands)
	}
}

// eliminateDefeatedEmpires eliminates every empire with no colonies, no colony
// ships and no postponed invasion waiting on a pending battle. It reports
// whether any empire was eliminated.
func (g *Game) eliminateDefeatedEmpires() bool {
	colonies := g.colonyCounts()
	colonyShips := make(map[uint]bool)
	for _, fleet := range g.Fleets {
		if fleet == nil {
			continue
		}
		for _, ship := range fleet.Ships {
			if ship.Type == "colony_ship" {
				colonyShips[fleet.Owner] = true
				break
			}
		}
	}
	invading := make(map[uint]bool)
	if g.hasActiveTacticalBattle() {
		for _, order := range g.PostponedInvasions {
			if fleet, err := g.getFleet(order.FleetID); err == nil && fleet != nil {
				invading[fleet.Owner] = true
			}
		}
	}
	eliminated := false
	for _, player := range g.Players {
		if player == nil || player.Eliminated {
			continue
		}
		if colonies[player.ID] == 0 && !colonyShips[player.ID] && !invading[player.ID] {
			player.Eliminated = true
			eliminated = true
			g.endWarsWith(player.ID)
			delete(g.TurnSubmissions, player.ID)
			if g.removeEliminatedShips(player.ID) {
				g.recordShipsLostEvents(player)
			}
		}
	}
	return eliminated
}

func (g *Game) colonyCounts() map[uint]int {
	colonies := make(map[uint]int)
	for _, star := range g.Galaxy.Stars {
		if star == nil {
			continue
		}
		for _, planet := range star.Planets {
			if planet != nil && planet.Owner != 0 {
				colonies[planet.Owner]++
			}
		}
	}
	return colonies
}

func (g *Game) hasActiveTacticalBattle() bool {
	for _, b := range g.PendingBattles {
		if b != nil && b.Status == model.TacticalBattleActive {
			return true
		}
	}
	return false
}

// removeEliminatedShips removes every ship and fleet owned by an eliminated
// empire, in orbit or in transit. Its ships in pending tactical battles are
// lost first. The battle continues while opposing sides remain, and a sole
// surviving side wins. It reports whether anything was removed.
func (g *Game) removeEliminatedShips(ownerID uint) bool {
	removed := false
	for _, b := range append([]*model.TacticalBattle(nil), g.PendingBattles...) {
		if b == nil || b.Status != model.TacticalBattleActive {
			continue
		}
		touched := false
		for _, ts := range b.Ships {
			if ts == nil || ts.OwnerID != ownerID || ts.Destroyed {
				continue
			}
			// Retreated ships would otherwise land in a new fleet when the
			// battle finishes. A ship that already left the fight is not
			// reported as destroyed in it.
			alreadyRetreated := ts.Retreated
			ts.Destroyed = true
			ts.Retreated = false
			ts.Retreating = false
			ts.RetreatDestinationStarID = 0
			if !alreadyRetreated {
				b.AppendEvent(model.BattleEvent{Type: "destroyed", ShipID: ts.ID})
			}
			touched = true
		}
		if !touched {
			continue
		}
		removed = true
		if g.checkTacticalBattleEnd(b) {
			continue
		}
		// The acting ship may have been one of the removed ships.
		if b.CurrentShip() == nil {
			g.seekLiveShip(b)
		}
		g.runAIUntilHumanOrEnd(b)
	}
	for _, fleet := range append([]*model.Fleet(nil), g.Fleets...) {
		if fleet != nil && fleet.Owner == ownerID {
			g.removeFleet(fleet)
			removed = true
		}
	}
	if player, err := g.getPlayer(ownerID); err == nil && player != nil {
		player.Fleets = nil
	}
	return removed
}

// recordShipsLostEvents tells the eliminated empire and every empire that has
// met it that its remaining ships are gone.
func (g *Game) recordShipsLostEvents(eliminated *model.Player) {
	text := fmt.Sprintf("%s's remaining ships have been lost.", eliminated.Name)
	for _, player := range g.Players {
		if player == nil {
			continue
		}
		if player.ID == eliminated.ID || hasContact(player, eliminated.ID) {
			g.recordTurnEvent(model.TurnEvent{Owner: player.ID, Kind: TurnEventShipsLost, Text: text, OtherID: eliminated.ID})
		}
	}
}

// removeShipsOfEliminatedEmpires cleans up saves made before eliminated
// empires lost their ships.
func (g *Game) removeShipsOfEliminatedEmpires() {
	for _, player := range g.Players {
		if player != nil && player.Eliminated {
			g.removeEliminatedShips(player.ID)
		}
	}
}
