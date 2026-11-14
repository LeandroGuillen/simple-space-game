package model

// Contact records that the owning player has met another empire. Contacts are
// created during turn resolution (first contact) and never removed; an
// eliminated empire stays on the list.
type Contact struct {
	PlayerID uint `json:"player_id"`
	// MetTurn is the stardate of the turn in which the empires first met.
	MetTurn float64 `json:"met_turn,omitempty"`
	// StarID is the system where the first contact happened.
	StarID uint `json:"star_id,omitempty"`
	// Relation is the diplomatic relation score, -100..+100, the clamped sum
	// of RelationBreakdown. It is the same on both sides and recomputed at the
	// end of every turn (and after a tactical battle); omitted means 0.
	Relation int `json:"relation,omitempty"`
	// RelationBreakdown lists the modifiers behind Relation. Omitted (older
	// saves, or every modifier 0) means all zero.
	RelationBreakdown RelationBreakdown `json:"relation_breakdown,omitzero"`
	// AtWar is set on both sides when either empire declares war (or a fight
	// auto-declares it). Omitted (older saves) means not at war. A war ends
	// when either empire is eliminated.
	AtWar bool `json:"at_war,omitempty"`
	// WarSince is the stardate of the turn in which the current war was
	// declared; omitted when not at war.
	WarSince float64 `json:"war_since,omitempty"`
	// PeaceTreaty is set on both sides while an accepted peace treaty is in
	// effect: no battles or invasions happen between the empires until war is
	// declared again (which clears it). Omitted means no treaty, the default
	// state, in which a fight that would start auto-declares war first.
	PeaceTreaty bool `json:"peace_treaty,omitempty"`
	// PeaceOfferSent is set while this player's peace offer to PlayerID waits
	// for an answer (only between human empires; an AI answers at once). The
	// other side's contact has PeaceOfferReceived. Omitted means no offer.
	PeaceOfferSent bool `json:"peace_offer_sent,omitempty"`
	// PeaceOfferReceived is set while PlayerID's peace offer to this player
	// waits for an Accept or Reject order. Omitted means no offer.
	PeaceOfferReceived bool `json:"peace_offer_received,omitempty"`
	// PeaceOfferTurn is the stardate of the turn the pending offer was made.
	PeaceOfferTurn float64 `json:"peace_offer_turn,omitempty"`
}

// RelationBreakdown holds the relation modifiers between two empires. Trade
// and NonAggression stay 0: those treaties are not implemented (war and peace
// only). There are no hidden personality, spy or government modifiers.
type RelationBreakdown struct {
	// War is -40 while the empires are at war.
	War int `json:"war,omitempty"`
	// RecentBattles is -10 for each battle between the two empires in the
	// last 5 turns (including the current one).
	RecentBattles int `json:"recent_battles,omitempty"`
	// PeaceTreaty is +10 while a peace treaty is in effect.
	PeaceTreaty int `json:"peace_treaty,omitempty"`
	// Trade would be +15 with a trade treaty (not implemented, always 0).
	Trade int `json:"trade,omitempty"`
	// NonAggression would be +10 with a non-aggression pact (not
	// implemented, always 0).
	NonAggression int `json:"non_aggression,omitempty"`
}

// HasPeaceTreatyWith reports whether p has a peace treaty in effect with
// otherID (and is therefore not at war with it).
func (p *Player) HasPeaceTreatyWith(otherID uint) bool {
	if p == nil {
		return false
	}
	for i := range p.Contacts {
		if p.Contacts[i].PlayerID == otherID {
			return p.Contacts[i].PeaceTreaty && !p.Contacts[i].AtWar
		}
	}
	return false
}
