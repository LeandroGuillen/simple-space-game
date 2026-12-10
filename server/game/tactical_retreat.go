package game

import (
	"slices"
	. "ssg/model"
)

// tacticalRetreatDestination picks the nearest other owned colony by
// straight-line map distance, else the fleet's previous star. Star gates are
// deliberately ignored: they shorten travel time but do not change map
// distance, and a retreat lands at the end of the battle regardless.
func (g *Game) tacticalRetreatDestination(b *TacticalBattle, ship *TacticalShip) uint {
	battleStar, err := g.getStar(b.StarID)
	if err != nil {
		return 0
	}
	var nearest *Star
	var nearestDistance float64
	for _, star := range g.playerOwnedSupplyStars(ship.OwnerID) {
		if star.ID == b.StarID {
			continue
		}
		distance := DistanceParsecs(float64(battleStar.X), float64(battleStar.Y), float64(star.X), float64(star.Y))
		if nearest == nil || distance < nearestDistance || (distance == nearestDistance && star.ID < nearest.ID) {
			nearest, nearestDistance = star, distance
		}
	}
	if nearest != nil {
		return nearest.ID
	}
	fleet, err := g.getFleet(ship.FleetID)
	if err != nil || fleet.PreviousStarID == 0 || fleet.PreviousStarID == b.StarID {
		return 0
	}
	if _, err := g.getStar(fleet.PreviousStarID); err != nil {
		return 0
	}
	return fleet.PreviousStarID
}

// queueTacticalRetreat stores the ship's retreat order. It reports false
// when there is nowhere to go.
func (g *Game) queueTacticalRetreat(b *TacticalBattle, ship *TacticalShip) bool {
	destination := g.tacticalRetreatDestination(b, ship)
	if destination == 0 {
		return false
	}
	ship.RetreatDestinationStarID = destination
	ship.RetreatToColony = g.starHasPlayerColony(destination, ship.OwnerID)
	ship.Retreating = true
	return true
}

// cancelTacticalRetreat drops a queued (not yet departed) retreat order.
func cancelTacticalRetreat(ship *TacticalShip) {
	ship.Retreating = false
	ship.RetreatDestinationStarID = 0
	ship.RetreatToColony = false
}

// confirmTacticalRetreat re-checks a queued retreat when the ship is about to
// leave. If the queued colony was lost meanwhile, the destination is
// recomputed with the normal rule (nearest other owned colony, else previous
// star); the lost colony itself is never kept. It reports false, after
// cancelling the order, when no valid destination remains, so the ship stays
// and fights.
func (g *Game) confirmTacticalRetreat(b *TacticalBattle, ship *TacticalShip) bool {
	queued := ship.RetreatDestinationStarID
	if queued != 0 && queued != b.StarID {
		if g.starHasPlayerColony(queued, ship.OwnerID) {
			return true
		}
		// The previous-star fallback never required ownership.
		if !ship.RetreatToColony {
			if _, err := g.getStar(queued); err == nil {
				return true
			}
		}
	}
	next := g.tacticalRetreatDestination(b, ship)
	if next == 0 || (ship.RetreatToColony && next == queued) {
		cancelTacticalRetreat(ship)
		return false
	}
	ship.RetreatDestinationStarID = next
	ship.RetreatToColony = g.starHasPlayerColony(next, ship.OwnerID)
	return true
}

func (g *Game) tacticalBattleForPlayer(b *TacticalBattle, playerID uint) *TacticalBattle {
	view := copyTacticalBattle(b)
	view.NonHostilePairs = nil
	view.PeacePartnerIDs = nil
	for _, ship := range view.Ships {
		if ship != nil && ship.OwnerID != playerID {
			ship.RetreatDestinationStarID = 0
			ship.RetreatToColony = false
			if !slices.Contains(view.PeacePartnerIDs, ship.OwnerID) && g.peaceTreatyBetween(playerID, ship.OwnerID) {
				view.PeacePartnerIDs = append(view.PeacePartnerIDs, ship.OwnerID)
			}
		}
	}
	// Preview availability for the acting owner without storing an order.
	if ship := view.CurrentShip(); ship != nil && ship.OwnerID == playerID && !ship.Retreating {
		ship.RetreatDestinationStarID = g.tacticalRetreatDestination(b, ship)
	}
	return view
}

// landTacticalRetreats moves departed ships into orbit at their destinations.
// The destination was re-checked when each ship left (confirmTacticalRetreat);
// it is not re-checked again here.
//
// A destination with its own pending battle gets a separate same-owner fleet
// so that battle's ship indexes stay valid. Those fleets are not merged after
// the destination battle ends; a later arrival or move merges them as usual.
func (g *Game) landTacticalRetreats(b *TacticalBattle) {
	type orbitKey struct{ ownerID, starID uint }
	destinations := map[orbitKey]*Fleet{}
	for _, ship := range b.Ships {
		if !ship.Retreated || ship.Destroyed {
			continue
		}
		key := orbitKey{ship.OwnerID, ship.RetreatDestinationStarID}
		fleet := destinations[key]
		if fleet == nil {
			// A fleet already in another battle must keep its original
			// roster until that battle reconciles its own ship indexes.
			if !g.hasPendingBattleAtStar(key.starID) {
				fleet = g.findOrbitFleet(key.ownerID, key.starID)
			}
			if fleet == nil {
				var err error
				fleet, err = g.newFleetAtStar(key.ownerID, key.starID, nil)
				if err != nil {
					continue
				}
			}
			// A new retreat fleet came from the battle star; an existing
			// orbit fleet keeps its own previous star.
			adoptPreviousStar(fleet, b.StarID)
			destinations[key] = fleet
		}
		fleet.Ships = append(fleet.Ships, g.fleetShipFor(ship))
	}
}
