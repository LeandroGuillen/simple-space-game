package model

// Tactical battle status values.
const (
	TacticalBattleActive   = "active"
	TacticalBattleFinished = "finished"
)

// Default tactical battle grid dimensions, MoO2-ish proportions. Battles add
// rows when needed to give every ship its own square.
const (
	TacticalGridWidth  = 14
	TacticalGridHeight = 10
)

// TacticalShip is one ship materialized onto the battle grid. FleetID and
// ShipIndex keep fleet provenance so survivors can be reconciled back into
// their fleets after the fight.
type TacticalShip struct {
	ID      uint `json:"id"`
	OwnerID uint `json:"owner_id"`

	FleetID   uint `json:"fleet_id"`
	ShipIndex int  `json:"ship_index"`

	Name       string `json:"name"`
	DesignName string `json:"design_name,omitempty"`
	HullSize   string `json:"hull_size,omitempty"`
	SizeRating int64  `json:"size_rating"`

	X int `json:"x"`
	Y int `json:"y"`

	CombatSpeed int   `json:"combat_speed"`
	Initiative  int64 `json:"initiative"`

	Beams           []Beam `json:"beams,omitempty"`
	BeamAttackBonus int64  `json:"beam_attack_bonus"`
	BeamDefense     int64  `json:"beam_defense"`

	// Shield copied from the ship's design. ShieldReduceDamage is subtracted
	// from every beam hit. Battles saved before shields mattered have neither
	// field, which means no shield and no reduction.
	ShieldName         string `json:"shield_name,omitempty"`
	ShieldReduceDamage int64  `json:"shield_reduce_damage,omitempty"`

	// Missile racks with this battle's ammo, filled from the design when the
	// battle starts. MissileEvasion is the target's evasion against missile
	// hit rolls. Battles saved before missiles have neither: no racks, ME 0.
	Missiles       []MissileRack `json:"missiles,omitempty"`
	MissileEvasion int64         `json:"missile_evasion,omitempty"`

	ShipStatus `json:"status"`

	// per-activation state
	MovesLeft int  `json:"moves_left"`
	HasFired  bool `json:"has_fired"`
	Destroyed bool `json:"destroyed"`

	Retreating               bool `json:"retreating,omitempty"`
	Retreated                bool `json:"retreated,omitempty"`
	RetreatDestinationStarID uint `json:"retreat_destination_star_id,omitempty"`
	// RetreatToColony records that the queued destination was an owned
	// colony rather than the previous-star fallback, so losing that colony
	// before departure forces a new destination.
	RetreatToColony bool `json:"retreat_to_colony,omitempty"`
}

// InCombat includes ships with a queued retreat until their departure.
func (ts *TacticalShip) InCombat() bool {
	return ts != nil && !ts.Destroyed && !ts.Retreated
}

// BattleEvent is one entry of the append-only battle log. Clients animate the
// battle by consuming events in sequence order.
type BattleEvent struct {
	Seq  int    `json:"seq"`
	Type string `json:"type"` // round_start | activation | move | fire | destroyed | retreating | retreat_cancelled | retreated | finished

	Round    int   `json:"round,omitempty"`
	ShipID   uint  `json:"ship_id,omitempty"`
	TargetID uint  `json:"target_id,omitempty"`
	FromX    int   `json:"from_x,omitempty"`
	FromY    int   `json:"from_y,omitempty"`
	X        int   `json:"x,omitempty"`
	Y        int   `json:"y,omitempty"`
	Damage   int64 `json:"damage,omitempty"`
	Hits     int   `json:"hits,omitempty"`
	Misses   int   `json:"misses,omitempty"`

	// WeaponKind is "missile" for missile launches; beam fire leaves both
	// fields empty, so older clients animate every fire event the same way.
	WeaponKind string `json:"weapon_kind,omitempty"`
	WeaponName string `json:"weapon_name,omitempty"`

	WinnerOwnerID uint `json:"winner_owner_id,omitempty"`
	Draw          bool `json:"draw,omitempty"`
}

// TacticalBattle is a server-authoritative interactive battle at a star. It is
// created during turn processing when a human player's fleet shares orbit with
// a hostile fleet, and resolved through battle action API calls.
type TacticalBattle struct {
	ID       uint    `json:"id"`
	GameTurn float64 `json:"game_turn"`
	StarID   uint    `json:"star_id"`
	Status   string  `json:"status"`

	GridWidth  int `json:"grid_width"`
	GridHeight int `json:"grid_height"`
	Round      int `json:"round"`

	Ships     []*TacticalShip `json:"ships"`
	TurnOrder []uint          `json:"turn_order"` // ship IDs in initiative order
	TurnIndex int             `json:"turn_index"` // position in TurnOrder of the acting ship

	HumanOwnerIDs []uint `json:"human_owner_ids"`
	// NonHostilePairs records the exceptions to free-for-all combat at deployment.
	NonHostilePairs [][2]uint `json:"non_hostile_pairs,omitempty"`
	// PeacePartnerIDs is populated only in a battle view for the requesting owner.
	PeacePartnerIDs []uint `json:"peace_partner_ids,omitempty"`

	WinnerOwnerID uint `json:"winner_owner_id,omitempty"`
	Draw          bool `json:"draw,omitempty"`

	Events []BattleEvent `json:"events"`
}

// AppendEvent adds an event to the battle log with the next sequence number.
func (b *TacticalBattle) AppendEvent(e BattleEvent) {
	e.Seq = len(b.Events) + 1
	b.Events = append(b.Events, e)
}

// ShipByID finds a battle ship by its battle-local ID.
func (b *TacticalBattle) ShipByID(id uint) *TacticalShip {
	for _, ts := range b.Ships {
		if ts.ID == id {
			return ts
		}
	}
	return nil
}

// CurrentShip returns the ship whose activation it is. Nil once the battle
// ended or if the order entry is stale (callers keep the index on live ships).
func (b *TacticalBattle) CurrentShip() *TacticalShip {
	if b.Status != TacticalBattleActive || b.TurnIndex >= len(b.TurnOrder) {
		return nil
	}
	ts := b.ShipByID(b.TurnOrder[b.TurnIndex])
	if !ts.InCombat() {
		return nil
	}
	return ts
}

// ShipAt returns the living ship occupying the square, if any.
func (b *TacticalBattle) ShipAt(x, y int) *TacticalShip {
	for _, ts := range b.Ships {
		if ts.InCombat() && ts.X == x && ts.Y == y {
			return ts
		}
	}
	return nil
}

// AnnounceActivation logs whose ship is up, for client turn indicators.
func (b *TacticalBattle) AnnounceActivation() {
	if ts := b.CurrentShip(); ts != nil {
		b.AppendEvent(BattleEvent{Type: "activation", ShipID: ts.ID, Round: b.Round})
	}
}

// OwnersWithLiveShips lists owner IDs that still have ships in the fight.
func (b *TacticalBattle) OwnersWithLiveShips() []uint {
	seen := map[uint]bool{}
	owners := []uint{}
	for _, ts := range b.Ships {
		if ts.InCombat() && !seen[ts.OwnerID] {
			seen[ts.OwnerID] = true
			owners = append(owners, ts.OwnerID)
		}
	}
	return owners
}

// IsHumanOwner reports whether ownerID fights this battle interactively.
func (b *TacticalBattle) IsHumanOwner(ownerID uint) bool {
	for _, id := range b.HumanOwnerIDs {
		if id == ownerID {
			return true
		}
	}
	return false
}

// BattleAction is a player's order for the currently acting ship.
type BattleAction struct {
	Type     string `json:"type"` // move | fire | done | wait | retreat | auto
	ShipID   uint   `json:"ship_id"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	TargetID uint   `json:"target_id"`
}
