package game

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	. "ssg/model"
)

// maxTacticalRounds bounds interactive battles the same way maxBattleRounds
// bounds auto-resolve: hitting the cap is a draw and ships disperse intact.
const maxTacticalRounds = 50

// aiPreferredRange is the distance AI ships try to close to before firing;
// inside it beam dissipation no longer reduces damage.
const aiPreferredRange = 2

// starHasHumanConflict reports whether any of the fleets at a contested star
// belongs to a player marked human, which upgrades the fight from instant
// auto-resolve to an interactive tactical battle.
func (g *Game) starHasHumanConflict(fleets []*Fleet) bool {
	for _, fleet := range fleets {
		player, err := g.getPlayer(fleet.Owner)
		if err == nil && player.IsHuman {
			return true
		}
	}
	return false
}

// createTacticalBattle materializes the fleets at starID onto the battle grid
// and stores the battle as pending. Ships act in initiative order; AI sides
// are played immediately until a human ship is up.
func (g *Game) createTacticalBattle(starID uint, fleets []*Fleet) *TacticalBattle {
	battle := &TacticalBattle{
		ID:         g.nextTacticalBattleID(),
		GameTurn:   g.CurrentTurn,
		StarID:     starID,
		Status:     TacticalBattleActive,
		GridWidth:  TacticalGridWidth,
		GridHeight: TacticalGridHeight,
		Round:      1,
	}

	ownerOrder := []uint{}
	shipsByOwner := map[uint][]*TacticalShip{}
	nextShipID := uint(1)
	shipCount := 0
	for _, fleet := range fleets {
		shipCount += len(fleet.Ships)
		player, _ := g.getPlayer(fleet.Owner)
		if _, seen := shipsByOwner[fleet.Owner]; !seen {
			ownerOrder = append(ownerOrder, fleet.Owner)
			if player != nil && player.IsHuman {
				battle.HumanOwnerIDs = append(battle.HumanOwnerIDs, fleet.Owner)
			}
		}
		for i, fs := range fleet.Ships {
			ship := materializeBattleShip(g, player, fs)
			ts := newTacticalShip(nextShipID, fleet, i, fs, ship, RaceCombatSpeedBonus(player))
			nextShipID++
			shipsByOwner[fleet.Owner] = append(shipsByOwner[fleet.Owner], ts)
		}
	}
	sort.SliceStable(ownerOrder, func(i, j int) bool { return ownerOrder[i] < ownerOrder[j] })
	sort.Slice(battle.HumanOwnerIDs, func(i, j int) bool { return battle.HumanOwnerIDs[i] < battle.HumanOwnerIDs[j] })

	// Fleets have no ship-count limit. Add rows when necessary so placement
	// can always find a distinct square for every ship.
	if rows := (shipCount + battle.GridWidth - 1) / battle.GridWidth; rows > battle.GridHeight {
		battle.GridHeight = rows
	}

	for sideIndex, ownerID := range ownerOrder {
		placeSide(battle, shipsByOwner[ownerID], sideIndex)
		battle.Ships = append(battle.Ships, shipsByOwner[ownerID]...)
	}
	battle.NonHostilePairs = g.nonHostileBattlePairs(ownerOrder, tacticalArmedOwners(battle))

	battle.TurnOrder = initiativeOrder(battle.Ships)
	for _, ts := range battle.Ships {
		ts.MovesLeft = ts.CombatSpeed
	}
	battle.AppendEvent(BattleEvent{Type: "round_start", Round: 1})
	battle.AnnounceActivation()

	g.PendingBattles = append(g.PendingBattles, battle)
	g.runAIUntilHumanOrEnd(battle)
	return battle
}

func newTacticalShip(id uint, fleet *Fleet, shipIndex int, fs FleetShip, ship *Ship, raceBonus int64) *TacticalShip {
	speed := int(ShipCombatSpeed(ship, raceBonus))
	return &TacticalShip{
		ID:                 id,
		OwnerID:            fleet.Owner,
		FleetID:            fleet.ID,
		ShipIndex:          shipIndex,
		Name:               fs.Name,
		DesignName:         fs.DesignName,
		HullSize:           ship.HullSize.Name,
		SizeRating:         ship.HullSize.SizeRating,
		CombatSpeed:        speed,
		Initiative:         int64(speed),
		Beams:              ship.Beams,
		BeamAttackBonus:    ship.Computer.BeamAttackBonus,
		BeamDefense:        ship.BeamDefense,
		ShieldName:         ship.Shield.Name,
		ShieldReduceDamage: ship.Shield.ReduceDamage,
		Missiles:           newMissileRacks(ship.Missiles),
		MissileEvasion:     ship.MissileEvasion,
		ShipStatus:         ship.ShipStatus,
	}
}

// ShipCombatSpeed is the single source of a ship's combat speed: the squares
// per round from its drive (or hull) plus the owner's race bonus. Battle setup
// and FleetShipCombatSpeed both use it.
func ShipCombatSpeed(ship *Ship, raceBonus int64) int64 {
	return TacticalCombatSpeed(ship.Drive, ship.HullSize) + raceBonus
}

// TacticalCombatSpeed returns the squares per round a ship's drive gives it in
// a tactical battle, before race bonuses. A drive's catalog combat_speed is
// used as-is (Nuclear's 0 is a real value, not "unset"), floored at 1 so every
// ship can still move. Only ships with no drive at all (civilian hulls and
// legacy data) fall back to the hull's base speed.
func TacticalCombatSpeed(drive Drive, hull HullSize) int64 {
	speed := drive.CombatSpeed
	if drive.Name == "" && drive.CombatSpeed == 0 {
		speed = hull.BaseSpeed
	}
	if speed < 1 {
		speed = 1
	}
	return speed
}

// placeSide lines a side's ships up along one edge of the grid: side 0 left,
// side 1 right, side 2 top, side 3 bottom. Overflow wraps to the next column
// (or row) inward, skipping squares claimed by earlier sides. The caller
// ensures the grid has enough capacity for all sides before placement.
func placeSide(b *TacticalBattle, ships []*TacticalShip, sideIndex int) {
	occupied := make(map[[2]int]bool, len(b.Ships)+len(ships))
	for _, ts := range b.Ships {
		occupied[[2]int{ts.X, ts.Y}] = true
	}
	nextCell := 0
	for _, ts := range ships {
		for {
			x, y := 0, 0
			switch sideIndex {
			case 0:
				x, y = nextCell/b.GridHeight, nextCell%b.GridHeight
			case 1:
				x, y = b.GridWidth-1-nextCell/b.GridHeight, nextCell%b.GridHeight
			case 2:
				x, y = nextCell%b.GridWidth, nextCell/b.GridWidth
			default:
				x, y = nextCell%b.GridWidth, b.GridHeight-1-nextCell/b.GridWidth
			}
			nextCell++
			position := [2]int{x, y}
			if occupied[position] {
				continue
			}
			ts.X, ts.Y = x, y
			occupied[position] = true
			break
		}
	}
}

// initiativeOrder sorts ship IDs by initiative (desc), then size (desc), then
// ID for stability.
func initiativeOrder(ships []*TacticalShip) []uint {
	sorted := make([]*TacticalShip, len(ships))
	copy(sorted, ships)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Initiative != sorted[j].Initiative {
			return sorted[i].Initiative > sorted[j].Initiative
		}
		if sorted[i].SizeRating != sorted[j].SizeRating {
			return sorted[i].SizeRating > sorted[j].SizeRating
		}
		return sorted[i].ID < sorted[j].ID
	})
	order := make([]uint, 0, len(sorted))
	for _, ts := range sorted {
		order = append(order, ts.ID)
	}
	return order
}

func chebyshev(ax, ay, bx, by int) int64 {
	dx := ax - bx
	if dx < 0 {
		dx = -dx
	}
	dy := ay - by
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return int64(dx)
	}
	return int64(dy)
}

// advanceActivation moves to the next living ship in turn order, starting a
// new round (and re-checking the round cap) when the order wraps.
func (g *Game) advanceActivation(b *TacticalBattle) {
	b.TurnIndex++
	g.seekLiveShip(b)
}

// seekLiveShip leaves TurnIndex on the next living ship at or after its
// current position, wrapping into new rounds as needed. The round cap turns
// the fight into a draw, so this always terminates.
func (g *Game) seekLiveShip(b *TacticalBattle) {
	for b.Status == TacticalBattleActive {
		if b.TurnIndex >= len(b.TurnOrder) {
			b.TurnIndex = 0
			b.Round++
			if b.Round > maxTacticalRounds {
				g.finishTacticalBattle(b, 0, true)
				return
			}
			for _, ts := range b.Ships {
				ts.MovesLeft = ts.CombatSpeed
				ts.HasFired = false
			}
			b.AppendEvent(BattleEvent{Type: "round_start", Round: b.Round})
		}
		ts := b.ShipByID(b.TurnOrder[b.TurnIndex])
		if ts.InCombat() {
			if ts.Retreating && !g.confirmTacticalRetreat(b, ts) {
				b.AppendEvent(BattleEvent{Type: "retreat_cancelled", ShipID: ts.ID})
			}
			if ts.Retreating {
				ts.Retreating = false
				ts.Retreated = true
				b.AppendEvent(BattleEvent{Type: "retreated", ShipID: ts.ID})
				if g.checkTacticalBattleEnd(b) {
					return
				}
				b.TurnIndex++
				continue
			}
			b.AnnounceActivation()
			return
		}
		b.TurnIndex++
	}
}

// ErrBattleNotFound is returned for missing battles and for battles the
// requesting player is not part of; the two cases are indistinguishable.
var ErrBattleNotFound = errors.New("battle not found")

// GetTacticalBattle returns a deep copy of a pending battle for an involved
// player. Unknown players and hidden battles return the same not-found error.
func (g *Game) GetTacticalBattle(battleID, playerID uint) (*TacticalBattle, error) {
	g.ensureMu()
	g.mu.RLock()
	defer g.mu.RUnlock()
	if _, err := g.getPlayer(playerID); err != nil {
		return nil, ErrBattleNotFound
	}
	for _, b := range g.PendingBattles {
		if b != nil && b.ID == battleID && tacticalBattleInvolvesPlayer(b, playerID) {
			return g.tacticalBattleForPlayer(b, playerID), nil
		}
	}
	return nil, ErrBattleNotFound
}

// ApplyBattleAction validates and applies one order from playerID for the
// currently acting ship, then plays AI sides until a human ship is up again
// or the battle ends. It returns a deep copy of the battle so callers can ship
// state + events back to the client without sharing live pointers.
func (g *Game) ApplyBattleAction(battleID, playerID uint, action BattleAction) (*TacticalBattle, error) {
	g.ensureMu()
	g.mu.Lock()
	defer g.mu.Unlock()
	// Unknown players, non-participants and missing ids all get the same
	// error and no battle copy, matching GetTacticalBattle, so the endpoint
	// neither leaks state nor reveals which battle ids exist.
	if _, err := g.getPlayer(playerID); err != nil {
		return nil, ErrBattleNotFound
	}
	var battle *TacticalBattle
	for _, b := range g.PendingBattles {
		if b != nil && b.ID == battleID && tacticalBattleInvolvesPlayer(b, playerID) {
			battle = b
			break
		}
	}
	if battle == nil {
		return nil, ErrBattleNotFound
	}
	view := func() *TacticalBattle { return g.tacticalBattleForPlayer(battle, playerID) }
	if battle.Status != TacticalBattleActive {
		return view(), fmt.Errorf("battle %d is finished", battleID)
	}
	ship := battle.CurrentShip()
	if ship == nil {
		return view(), fmt.Errorf("no ship is currently acting")
	}
	if ship.OwnerID != playerID {
		return view(), fmt.Errorf("it is not player %d's turn to act", playerID)
	}
	if action.ShipID != 0 && action.ShipID != ship.ID {
		return view(), fmt.Errorf("ship %d is not the acting ship (%d is)", action.ShipID, ship.ID)
	}

	switch action.Type {
	case "move":
		if err := g.moveTacticalShip(battle, ship, action.X, action.Y); err != nil {
			return view(), err
		}
	case "fire":
		if err := g.fireTacticalShip(battle, ship, action.TargetID); err != nil {
			return view(), err
		}
	case "done":
		g.advanceActivation(battle)
	case "wait":
		g.battleWait(battle)
	case "retreat":
		if !g.queueTacticalRetreat(battle, ship) {
			return view(), fmt.Errorf("cannot retreat: no other owned colony or previous star")
		}
		battle.AppendEvent(BattleEvent{Type: "retreating", ShipID: ship.ID})
		g.advanceActivation(battle)
	case "auto":
		g.aiActivate(battle, ship)
	default:
		return view(), fmt.Errorf("unknown battle action %q", action.Type)
	}

	g.runAIUntilHumanOrEnd(battle)
	if battle.Status == TacticalBattleFinished {
		g.evaluateConquest()
		g.TurnStatus = g.calculateTurnStatus()
	}
	return view(), nil
}

func (g *Game) moveTacticalShip(b *TacticalBattle, ship *TacticalShip, x, y int) error {
	if x < 0 || x >= b.GridWidth || y < 0 || y >= b.GridHeight {
		return fmt.Errorf("destination (%d,%d) is off the grid", x, y)
	}
	if other := b.ShipAt(x, y); other != nil && other != ship {
		return fmt.Errorf("square (%d,%d) is occupied", x, y)
	}
	cost := int(chebyshev(ship.X, ship.Y, x, y))
	if cost == 0 {
		return nil
	}
	if cost > ship.MovesLeft {
		return fmt.Errorf("not enough movement: need %d, have %d", cost, ship.MovesLeft)
	}
	fromX, fromY := ship.X, ship.Y
	ship.MovesLeft -= cost
	ship.X = x
	ship.Y = y
	b.AppendEvent(BattleEvent{
		Type: "move", ShipID: ship.ID,
		FromX: fromX, FromY: fromY, X: x, Y: y,
	})
	return nil
}

// fireTacticalShip fires every beam on the ship at the target, one volley per
// activation. Hit chance, dissipation and per-hit shield reduction reuse the
// auto-resolve combat math. Missile racks launch one missile each instead:
// they hit on launch at any distance and spend one ammo per missile.
func (g *Game) fireTacticalShip(b *TacticalBattle, ship *TacticalShip, targetID uint) error {
	if ship.HasFired {
		return fmt.Errorf("ship %d already fired this round", ship.ID)
	}
	if len(ship.Beams) == 0 && len(ship.Missiles) == 0 {
		return fmt.Errorf("ship %d has no weapons", ship.ID)
	}
	if len(ship.Beams) == 0 && !missilesLoaded(ship.Missiles) {
		return fmt.Errorf("ship %d is out of missiles", ship.ID)
	}
	target := b.ShipByID(targetID)
	if !target.InCombat() {
		return fmt.Errorf("target %d is not a living ship", targetID)
	}
	if target.OwnerID == ship.OwnerID {
		return fmt.Errorf("cannot fire on a friendly ship")
	}
	if g.peaceTreatyBetween(ship.OwnerID, target.OwnerID) {
		return fmt.Errorf("cannot fire on a ship protected by a peace treaty")
	}

	attacker, _ := g.getPlayer(ship.OwnerID)
	defender, _ := g.getPlayer(target.OwnerID)
	distance := chebyshev(ship.X, ship.Y, target.X, target.Y)
	attackBonus := ship.BeamAttackBonus + shipRaceAttackBonus(attacker, ship.BeamAttackBonus)
	defense := target.BeamDefense + shipRaceDefenseBonus(defender, target.BeamDefense)
	chance := GetChanceToHit(Computer{BeamAttackBonus: attackBonus}, defense, 0, distance)

	ship.HasFired = true
	if len(ship.Beams) > 0 {
		totalDamage := int64(0)
		hits, misses := 0, 0
		for _, beam := range ship.Beams {
			if randomFloat64() <= chance {
				hits++
				totalDamage += shieldedHitDamage(GetDamage(beam, distance), target.ShieldReduceDamage)
			} else {
				misses++
			}
		}
		applyTacticalDamage(target, totalDamage)
		b.AppendEvent(BattleEvent{
			Type: "fire", ShipID: ship.ID, TargetID: target.ID,
			Damage: totalDamage, Hits: hits, Misses: misses,
		})
	}
	if target.CurrentStructureHP > 0 && missilesLoaded(ship.Missiles) {
		volley := launchMissiles(ship.Missiles, target.MissileEvasion, target.ShieldReduceDamage)
		applyTacticalDamage(target, volley.damage)
		b.AppendEvent(BattleEvent{
			Type: "fire", ShipID: ship.ID, TargetID: target.ID,
			Damage: volley.damage, Hits: volley.hits, Misses: volley.misses,
			WeaponKind: "missile", WeaponName: volley.name,
		})
	}
	if target.CurrentStructureHP <= 0 {
		target.Destroyed = true
		cancelTacticalRetreat(target)
		b.AppendEvent(BattleEvent{Type: "destroyed", ShipID: target.ID})
		g.checkTacticalBattleEnd(b)
	}
	return nil
}

// applyTacticalDamage mirrors FireOn's armor-then-structure damage model.
func applyTacticalDamage(target *TacticalShip, damage int64) {
	if damage <= 0 {
		return
	}
	if target.CurrentArmorHP >= damage {
		target.CurrentArmorHP -= damage
		return
	}
	spill := damage - target.CurrentArmorHP
	target.CurrentArmorHP = 0
	if spill < target.CurrentStructureHP {
		target.CurrentStructureHP -= spill
	} else {
		target.CurrentStructureHP = 0
	}
}

// battleWait defers the acting ship to the end of the current round. After
// the rotation TurnIndex already points at the next entry, so seek from there.
func (g *Game) battleWait(b *TacticalBattle) {
	if b.TurnIndex == len(b.TurnOrder)-1 {
		return
	}
	id := b.TurnOrder[b.TurnIndex]
	b.TurnOrder = append(b.TurnOrder[:b.TurnIndex], b.TurnOrder[b.TurnIndex+1:]...)
	b.TurnOrder = append(b.TurnOrder, id)
	g.seekLiveShip(b)
}

func (g *Game) checkTacticalBattleEnd(b *TacticalBattle) bool {
	if b.Status != TacticalBattleActive {
		return true
	}
	owners := b.OwnersWithLiveShips()
	if len(owners) > 1 && g.hasBattleOpponents(owners, tacticalArmedOwners(b)) {
		return false
	}
	winner := uint(0)
	if len(owners) == 1 {
		winner = owners[0]
	}
	g.finishTacticalBattle(b, winner, winner == 0)
	return true
}

// Recheck pending battles when diplomacy may have changed. Use a snapshot
// because finishing a battle removes it and releases postponed invasions.
func (g *Game) checkPendingTacticalBattleEnds() {
	for _, battle := range append([]*TacticalBattle(nil), g.PendingBattles...) {
		if battle != nil {
			g.checkTacticalBattleEnd(battle)
		}
	}
}

// finishTacticalBattle reconciles survivors back into their fleets, records a
// BattleReport (same shape the auto-resolve path produces), and removes the
// battle from the pending list.
func (g *Game) finishTacticalBattle(b *TacticalBattle, winnerOwnerID uint, draw bool) {
	if b.Status == TacticalBattleFinished {
		return
	}
	b.Status = TacticalBattleFinished
	b.WinnerOwnerID = winnerOwnerID
	b.Draw = draw
	b.AppendEvent(BattleEvent{Type: "finished", WinnerOwnerID: winnerOwnerID, Draw: draw, Round: b.Round})

	report := &BattleReport{
		ID:            g.nextBattleReportID(),
		Turn:          g.CurrentTurn,
		StarID:        b.StarID,
		WinnerOwnerID: winnerOwnerID,
		Rounds:        b.Round,
		Draw:          draw,
	}
	if star, err := g.getStar(b.StarID); err == nil {
		report.X = float64(star.X)
		report.Y = float64(star.Y)
	}

	// Group battle ships by owner for the report, and by fleet for pruning.
	ownerOrder := []uint{}
	byOwner := map[uint][]*TacticalShip{}
	survivorsByFleet := map[uint]map[int]bool{}
	fleetIDs := []uint{}
	seenFleet := map[uint]bool{}
	for _, ts := range b.Ships {
		if ts == nil {
			continue
		}
		if _, ok := byOwner[ts.OwnerID]; !ok {
			ownerOrder = append(ownerOrder, ts.OwnerID)
		}
		byOwner[ts.OwnerID] = append(byOwner[ts.OwnerID], ts)
		if !seenFleet[ts.FleetID] {
			seenFleet[ts.FleetID] = true
			fleetIDs = append(fleetIDs, ts.FleetID)
		}
		// A fight can end before a queued ship reaches its next activation.
		if ts.Retreating {
			cancelTacticalRetreat(ts)
		}
		if ts.InCombat() {
			if survivorsByFleet[ts.FleetID] == nil {
				survivorsByFleet[ts.FleetID] = map[int]bool{}
			}
			survivorsByFleet[ts.FleetID][ts.ShipIndex] = true
		}
	}
	sort.Slice(ownerOrder, func(i, j int) bool { return ownerOrder[i] < ownerOrder[j] })
	report.NonHostilePairs = g.tacticalReportNonHostilePairs(b, ownerOrder)

	for _, ownerID := range ownerOrder {
		side := BattleSide{OwnerID: ownerID, OriginalShips: []FleetShip{}, SurvivingShips: []FleetShip{}}
		for _, ts := range byOwner[ownerID] {
			original := g.fleetShipFor(ts)
			side.OriginalShips = append(side.OriginalShips, original)
			if ts.Destroyed {
				side.DestroyedCount++
			} else {
				side.SurvivingShips = append(side.SurvivingShips, original)
				if ts.Retreated {
					side.RetreatedCount++
				}
			}
		}
		report.Sides = append(report.Sides, side)
	}
	g.BattleReports = append(g.BattleReports, report)
	g.recordBattleEvent(report)
	g.updateRelations()

	// Read original ship indexes and allocate destination fleets before
	// pruning source fleets. The allocator can reuse removed fleet IDs.
	g.landTacticalRetreats(b)

	for _, fleetID := range fleetIDs {
		fleet, err := g.getFleet(fleetID)
		if err != nil {
			continue
		}
		surviving := survivorsByFleet[fleetID]
		if len(surviving) == 0 {
			g.removeFleet(fleet)
			continue
		}
		kept := make([]FleetShip, 0, len(surviving))
		for i := range fleet.Ships {
			if surviving[i] {
				kept = append(kept, fleet.Ships[i])
			}
		}
		fleet.Ships = kept
	}

	g.removePendingBattle(b.ID)
	// MoO2: ground invasions wait for the orbital fight. Release any Invade
	// orders that were postponed for this star now that fleets are reconciled.
	g.releasePostponedInvasionsAtStar(b.StarID)
}

// Peace can take effect between deployment and the first tactical action.
// Keep earlier combat in the record if either side already fired.
func (g *Game) tacticalReportNonHostilePairs(b *TacticalBattle, owners []uint) [][2]uint {
	pairs := cloneSlice(b.NonHostilePairs)
	current := g.nonHostileBattlePairs(owners, tacticalArmedOwners(b))
	if len(current) == 0 {
		return pairs
	}
	shipOwners := make(map[uint]uint, len(b.Ships))
	for _, ship := range b.Ships {
		if ship != nil {
			shipOwners[ship.ID] = ship.OwnerID
		}
	}
	fired := map[[2]uint]bool{}
	for _, event := range b.Events {
		if event.Type == "fire" {
			a, target := shipOwners[event.ShipID], shipOwners[event.TargetID]
			fired[[2]uint{min(a, target), max(a, target)}] = true
		}
	}
	for _, pair := range current {
		if !fired[pair] && !slices.Contains(pairs, pair) {
			pairs = append(pairs, pair)
		}
	}
	return pairs
}

// fleetShipFor recovers the original FleetShip a tactical ship came from. The
// fleet is untouched while the battle is pending, so index lookup is safe;
// fall back to a name-only shell if anything shifted.
func (g *Game) fleetShipFor(ts *TacticalShip) FleetShip {
	fleet, err := g.getFleet(ts.FleetID)
	if err == nil && ts.ShipIndex >= 0 && ts.ShipIndex < len(fleet.Ships) {
		return fleet.Ships[ts.ShipIndex]
	}
	return FleetShip{Name: ts.Name, DesignName: ts.DesignName}
}

func (g *Game) removePendingBattle(battleID uint) {
	kept := make([]*TacticalBattle, 0, len(g.PendingBattles))
	for _, b := range g.PendingBattles {
		if b != nil && b.ID != battleID {
			kept = append(kept, b)
		}
	}
	g.PendingBattles = kept
}

func (g *Game) nextTacticalBattleID() uint {
	max := uint(0)
	for _, b := range g.PendingBattles {
		if b != nil && b.ID > max {
			max = b.ID
		}
	}
	// Battle report IDs share the counter so battle IDs stay unique across a
	// game even after battles resolve into reports.
	for _, r := range g.BattleReports {
		if r != nil && r.ID > max {
			max = r.ID
		}
	}
	return max + 1
}

// runAIUntilHumanOrEnd plays AI-owned ship activations until a human-owned
// ship is up or the battle is over.
func (g *Game) runAIUntilHumanOrEnd(b *TacticalBattle) {
	for b.Status == TacticalBattleActive {
		ship := b.CurrentShip()
		if ship == nil || b.IsHumanOwner(ship.OwnerID) {
			return
		}
		g.aiActivate(b, ship)
	}
}

// aiActivate plays one ship's activation: close toward the nearest enemy to
// point-blank dissipation range, fire everything, end activation. Missile
// ships fire from wherever the move left them while they have ammo; once
// empty they only move.
func (g *Game) aiActivate(b *TacticalBattle, ship *TacticalShip) {
	target := g.nearestEnemy(b, ship)
	if target != nil {
		aiMoveToward(b, ship, target, g)
		if (len(ship.Beams) > 0 || missilesLoaded(ship.Missiles)) && !ship.HasFired {
			_ = g.fireTacticalShip(b, ship, target.ID)
		}
	}
	if b.Status == TacticalBattleActive {
		g.advanceActivation(b)
	}
}

// tacticalArmedOwners uses the deployed roster. Expending ammunition or
// losing a warship does not change which owners brought weapons to battle.
// An empty map lets unarmed battles from before v0.29.2 play out normally.
func tacticalArmedOwners(b *TacticalBattle) map[uint]bool {
	armed := map[uint]bool{}
	for _, ship := range b.Ships {
		if ship != nil && (len(ship.Beams) > 0 || len(ship.Missiles) > 0) {
			armed[ship.OwnerID] = true
		}
	}
	return armed
}

func (g *Game) nearestEnemy(b *TacticalBattle, ship *TacticalShip) *TacticalShip {
	armed := tacticalArmedOwners(b)
	var best *TacticalShip
	bestDist := int64(1 << 30)
	for _, ts := range b.Ships {
		if !ts.InCombat() || !g.battleOpponents(ship.OwnerID, ts.OwnerID, armed) {
			continue
		}
		d := chebyshev(ship.X, ship.Y, ts.X, ts.Y)
		if d < bestDist || (d == bestDist && best != nil && ts.ID < best.ID) {
			best = ts
			bestDist = d
		}
	}
	return best
}

// aiMoveToward steps the ship one square at a time toward the target until it
// reaches aiPreferredRange or runs out of moves; occupied squares stop it.
func aiMoveToward(b *TacticalBattle, ship *TacticalShip, target *TacticalShip, g *Game) {
	fromX, fromY := ship.X, ship.Y
	for ship.MovesLeft > 0 && chebyshev(ship.X, ship.Y, target.X, target.Y) > aiPreferredRange {
		stepX := ship.X + sign(target.X-ship.X)
		stepY := ship.Y + sign(target.Y-ship.Y)
		if b.ShipAt(stepX, stepY) != nil {
			break
		}
		ship.X = stepX
		ship.Y = stepY
		ship.MovesLeft--
	}
	if ship.X != fromX || ship.Y != fromY {
		b.AppendEvent(BattleEvent{
			Type: "move", ShipID: ship.ID,
			FromX: fromX, FromY: fromY, X: ship.X, Y: ship.Y,
		})
	}
}

func sign(v int) int {
	if v > 0 {
		return 1
	}
	if v < 0 {
		return -1
	}
	return 0
}

// autoResolveLeftoverBattles force-finishes any still-pending battles by
// letting the AI play every side. Called at the start of turn processing so a
// stale pending battle can never wedge the game.
func (g *Game) autoResolveLeftoverBattles() {
	for len(g.PendingBattles) > 0 {
		b := g.PendingBattles[0]
		if b != nil && b.Status == TacticalBattleActive && g.checkTacticalBattleEnd(b) {
			continue
		}
		humans := b.HumanOwnerIDs
		b.HumanOwnerIDs = nil
		g.runAIUntilHumanOrEnd(b)
		if b.Status == TacticalBattleActive {
			// Should be unreachable; finish as a draw rather than loop.
			b.HumanOwnerIDs = humans
			g.finishTacticalBattle(b, 0, true)
		}
	}
}
