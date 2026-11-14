package model

// TurnEvent describes a player-owned event from the most recently resolved turn.
type TurnEvent struct {
	Owner    uint   `json:"owner"`
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	PlanetID uint   `json:"planet_id,omitempty"`
	StarID   uint   `json:"star_id,omitempty"`
	FleetID  uint   `json:"fleet_id,omitempty"`
	// OtherID is the other empire a diplomacy event is about (for example
	// the empire at war with Owner). Omitted for other events.
	OtherID uint `json:"other_id,omitempty"`
	// ActorID is the empire that declared war, on a declared_war event with
	// cause "declared". Omitted for mutual or automatic declarations.
	ActorID uint `json:"actor_id,omitempty"`
	// Cause says how a declared_war event's war started: "declared" (ActorID
	// declared on the other), "mutual" (both declared the same turn) or
	// "automatic" (a fight or invasion started it). Omitted for other events
	// and in older saves.
	Cause string `json:"cause,omitempty"`
}

// Causes of a declared_war turn event.
const (
	WarCauseDeclared  = "declared"
	WarCauseMutual    = "mutual"
	WarCauseAutomatic = "automatic"
)
