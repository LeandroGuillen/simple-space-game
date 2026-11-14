package model

type BuildCommand struct {
	PlanetID   uint     `json:"planetId"`
	Building   string   `json:"building"`
	BuildQueue []string `json:"build_queue,omitempty"`
}
type MovePopulationCommand struct {
	PlanetID   uint  `json:"planetId"`
	Farmers    int64 `json:"farmers"`
	Workers    int64 `json:"workers"`
	Scientists int64 `json:"scientists"`
}

type SelectResearchCommand struct {
	TechName string `json:"tech_name"`
}

type ColonizeCommand struct {
	PlanetID uint `json:"planet_id"`
	FleetID  uint `json:"fleet_id,omitempty"`
}

type ArtificialPlanetCommand struct {
	SourcePlanetID uint `json:"source_planet_id,omitempty"`
	TargetPlanetID uint `json:"target_planet_id"`
}

type PrepareColonyShipCommand struct {
	FleetID uint `json:"fleet_id"`
}

type FleetMoveCommand struct {
	FleetID           uint    `json:"fleet_id"`
	DestinationStarID uint    `json:"destination_star_id"`
	ShipIndexes       *[]uint `json:"ship_indexes,omitempty"`
}

type BuyProductionCommand struct {
	PlanetID uint `json:"planetId"`
}

type TransferPopulationCommand struct {
	SourcePlanetID      uint `json:"source_planet_id"`
	DestinationPlanetID uint `json:"destination_planet_id"`
	PopulationUnits     uint `json:"population_units"`
}

type InvadeCommand struct {
	FleetID        uint    `json:"fleet_id"`
	TargetPlanetID uint    `json:"target_planet_id"`
	ShipIndexes    *[]uint `json:"ship_indexes,omitempty"`
}

// DeclareWarCommand declares war on a contacted, non-eliminated empire. It
// resolves with the simultaneous turn.
type DeclareWarCommand struct {
	PlayerID uint `json:"player_id"`
}

// OfferPeaceCommand offers peace to an empire the player is at war with. It
// resolves with the turn: an AI empire answers at once, a human empire gets a
// pending offer to accept or reject on a later turn.
type OfferPeaceCommand struct {
	PlayerID uint `json:"player_id"`
}

// AnswerPeaceCommand accepts or rejects (depending on the list it is in) the
// pending peace offer PlayerID made to the player.
type AnswerPeaceCommand struct {
	PlayerID uint `json:"player_id"`
}

type SetTaxRateCommand struct {
	Rate float64 `json:"rate"`
}

type Commands struct {
	SetTaxRate           *SetTaxRateCommand           `json:"set_tax_rate,omitempty"`
	Build                []*BuildCommand              `json:"build"`
	MovePopulation       []*MovePopulationCommand     `json:"movePopulation,omitempty"`
	TransferPopulation   []*TransferPopulationCommand `json:"transfer_population,omitempty"`
	SelectResearch       *SelectResearchCommand       `json:"selectResearch,omitempty"`
	Colonize             *ColonizeCommand             `json:"colonize,omitempty"`
	ColonizeMany         []*ColonizeCommand           `json:"colonize_many,omitempty"`
	ArtificialPlanet     *ArtificialPlanetCommand     `json:"artificial_planet,omitempty"`
	ArtificialPlanetMany []*ArtificialPlanetCommand   `json:"artificial_planet_many,omitempty"`
	ColonyShip           *PrepareColonyShipCommand    `json:"colony_ship,omitempty"`
	FleetMove            []*FleetMoveCommand          `json:"fleet_move,omitempty"`
	Invade               []*InvadeCommand             `json:"invade,omitempty"`
	BuyProduction        []*BuyProductionCommand      `json:"buy_production,omitempty"`
	MutateRace           *MutateRaceCommand           `json:"mutate_race,omitempty"`
	DesignShip           *DesignShipCommand           `json:"design_ship,omitempty"`
	DeclareWar           []*DeclareWarCommand         `json:"declare_war,omitempty"`
	OfferPeace           []*OfferPeaceCommand         `json:"offer_peace,omitempty"`
	AcceptPeace          []*AnswerPeaceCommand        `json:"accept_peace,omitempty"`
	RejectPeace          []*AnswerPeaceCommand        `json:"reject_peace,omitempty"`
}

type MutateRaceCommand struct {
	TraitIDs []string `json:"trait_ids"`
}

type DesignShipCommand struct {
	Name     string `json:"name"`
	Hull     string `json:"hull"`
	Drive    string `json:"drive"`
	Armor    string `json:"armor"`
	Computer string `json:"computer"`
	FuelCell string `json:"fuel_cell"`
	Shield   string `json:"shield"`
	Beam     string `json:"beam"`
}
