package game

import (
	"slices"
	. "ssg/model"
)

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

func (g *Game) tacticalBattleForPlayer(b *TacticalBattle, playerID uint) *TacticalBattle {
	view := copyTacticalBattle(b)
	view.NonHostilePairs = nil
	view.PeacePartnerIDs = nil
	for _, ship := range view.Ships {
		if ship != nil && ship.OwnerID != playerID {
			ship.RetreatDestinationStarID = 0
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
			fleet.PreviousStarID = b.StarID
			destinations[key] = fleet
		}
		fleet.Ships = append(fleet.Ships, g.fleetShipFor(ship))
	}
}
