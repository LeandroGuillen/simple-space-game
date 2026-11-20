import type {
  BuildingViewModel,
  PlanetViewModel,
  PlayerAvailabilityViewModel,
  ShipDesignViewModel,
} from './types/domain';

const AUTOBUILD_EXCLUDED_PROJECTS = new Set([
  'Colony Base',
  'Colony Ship',
  'Artificial Planet Construction',
  'Terraforming',
  'Gaia Transformation',
  'Outpost Ship',
  'Transport',
  'Freighters',
  'Spy',
  'Android Farmers',
  'Android Workers',
  'Android Scientists',
]);

export function isAutobuildProject(project: Pick<BuildingViewModel, 'name'>): boolean {
  if (AUTOBUILD_EXCLUDED_PROJECTS.has(project.name)) {
    return false;
  }
  return !project.name.endsWith(' Ship');
}

export const GRAVITY_GENERATOR_BUILDING_NAME = 'Gravity Generator';

const PLANET_GRAVITY_LOW = 1;
const PLANET_GRAVITY_NORMAL = 2;
const PLANET_GRAVITY_HIGH = 3;

export function preferredGravityForRace(traitIds: string[] | undefined): number {
  if (!traitIds) return PLANET_GRAVITY_NORMAL;
  if (traitIds.includes('low_g_world')) return PLANET_GRAVITY_LOW;
  if (traitIds.includes('high_g_world')) return PLANET_GRAVITY_HIGH;
  return PLANET_GRAVITY_NORMAL;
}

// Toxic, Radiated, and Barren planet environments (see PlanetEnvironment enum).
const HOSTILE_ENVIRONMENTS = new Set([3, 4, 5]);
const BIOMORPHIC_FUNGI_TECH = 'Biomorphic Fungi';

// buildingIsFarmerBonusOnly reports whether a building's sole effect is increasing
// food per farmer (e.g. Soil Enrichment, Weather Controller, Android Farmers).
function buildingIsFarmerBonusOnly(
  project: Partial<Pick<BuildingViewModel, 'grants'>>,
): boolean {
  const modifiers = project.grants?.modifiers ?? [];
  return (
    modifiers.length > 0 &&
    modifiers.every((modifier) => modifier.name === 'food_per_farmer')
  );
}

export function isBuildingApplicableToPlanet(
  project: Pick<BuildingViewModel, 'name'> & Partial<Pick<BuildingViewModel, 'grants'>>,
  planet: Pick<PlanetViewModel, 'gravity' | 'environment' | 'buildings'>,
  raceTraitIds: string[] | undefined,
  researchedTechs?: ReadonlySet<string>,
): boolean {
  if (project.name === GRAVITY_GENERATOR_BUILDING_NAME) {
    return planet.gravity !== preferredGravityForRace(raceTraitIds);
  }
  if (project.name === 'Terraforming') {
    return canTerraformPlanet(planet);
  }
  if (project.name === 'Gaia Transformation') {
    return canGaiaTransformPlanet(planet);
  }
  // Farmer-bonus-only buildings are useless on hostile worlds until Biomorphic
  // Fungi lets farmers produce food there. Flat-food buildings are unaffected.
  if (
    HOSTILE_ENVIRONMENTS.has(planet.environment) &&
    !researchedTechs?.has(BIOMORPHIC_FUNGI_TECH) &&
    buildingIsFarmerBonusOnly(project)
  ) {
    return false;
  }
  return true;
}

const TERRAFORM_TRANSITIONS: Record<number, number[]> = {
  3: [5],
  4: [5],
  5: [6, 8],
  6: [7],
  8: [9],
  7: [11],
  9: [11],
  10: [11],
};

const TERRAFORM_PREREQUISITES: Record<number, string> = {
  3: 'Weather Controller',
  4: 'Planetary Radiation Shield',
};

export function canTerraformPlanet(
  planet: Pick<PlanetViewModel, 'environment' | 'buildings'>,
): boolean {
  const targets = TERRAFORM_TRANSITIONS[planet.environment];
  if (!targets || targets.length === 0) return false;
  const prereq = TERRAFORM_PREREQUISITES[planet.environment];
  if (prereq && !planet.buildings.some((b) => b.name === prereq)) return false;
  return true;
}

// Terran planet environment (see PlanetEnvironment enum).
const TERRAN_ENVIRONMENT = 11;

// Gaia Transformation turns a Terran world into a Gaia world, so it is only
// buildable on Terran planets.
export function canGaiaTransformPlanet(
  planet: Pick<PlanetViewModel, 'environment'>,
): boolean {
  return planet.environment === TERRAN_ENVIRONMENT;
}

type ToggleQueuedProjectOptions = {
  maxQueueSize?: number;
  isRepeatable?: boolean;
  tradeGoodsId?: number;
  terminalProjectIds?: number[];
};

export function toggleQueuedConstructionProject(
  currentProjects: BuildingViewModel[],
  project: BuildingViewModel,
  options: ToggleQueuedProjectOptions = {},
): BuildingViewModel[] {
  const maxQueueSize = options.maxQueueSize ?? 10;
  const terminalProjectIds = options.terminalProjectIds ?? [options.tradeGoodsId ?? 0];
  const isRepeatable = options.isRepeatable ?? false;

  if (!isRepeatable) {
    const existingIndex = currentProjects.findIndex(
      (queuedProject) =>
        constructionProjectKey(queuedProject) === constructionProjectKey(project),
    );
    if (existingIndex >= 0) {
      return currentProjects.filter((_, index) => index !== existingIndex);
    }
  }

  const projects =
    !terminalProjectIds.includes(project.id) &&
    currentProjects.length === 1 &&
    terminalProjectIds.includes(currentProjects[0]?.id ?? Number.NaN)
      ? []
      : currentProjects;

  if (projects.length >= maxQueueSize) {
    return projects;
  }

  return [...projects, project];
}

// The only hull the server can currently produce from the construction queue
// (see shipDesignProductionCost in server/game/ship_design_production.go).
export const BUILDABLE_SHIP_DESIGN_HULL = 'Frigate';

// Ship projects are identified by name and use this reserved ID for their type.
export const SHIP_DESIGN_PROJECT_ID = -10000;

export function isShipDesignProject(project: BuildingViewModel): boolean {
  return project.id === SHIP_DESIGN_PROJECT_ID;
}

export function constructionProjectKey(project: BuildingViewModel): string | number {
  return isShipDesignProject(project) ? project.name : project.id;
}

export type ConstructionShipDesignEntry = {
  design: ShipDesignViewModel;
  /** Null when the design can be queued; otherwise why it is disabled. */
  disabledReason: string | null;
};

type ShipDesignAvailability = Pick<
  PlayerAvailabilityViewModel,
  'hullSizes' | 'drives' | 'armors' | 'computers' | 'fuelCells' | 'shields' | 'beams' | 'missiles'
>;

// shipDesignDisabledReason mirrors the server's playerCanBuildShipDesign: every
// weapon and component must be researched and the hull must be producible.
export function shipDesignDisabledReason(
  design: ShipDesignViewModel,
  available: ShipDesignAvailability | null | undefined,
): string | null {
  const beams = new Set(available?.beams ?? []);
  const missiles = new Set(available?.missiles ?? []);
  const designBeams = design.beams ?? (design.beam ? [design.beam] : []);
  const designMissiles = design.missiles ?? (design.missile ? [design.missile] : []);
  for (const beam of designBeams) {
    if (!beams.has(beam)) return `Beam ${beam} not researched`;
  }
  for (const missile of designMissiles) {
    if (!missiles.has(missile)) return `Missile ${missile} not researched`;
  }
  const parts: [string, string, string[] | undefined][] = [
    ['Hull', design.hullSize.name, available?.hullSizes],
    ['Drive', design.drive.name, available?.drives],
    ['Armor', design.armor.name, available?.armors],
    ['Computer', design.computer.name, available?.computers],
    ['Fuel cell', design.fuelCell.name, available?.fuelCells],
    ['Shield', design.shield.name, available?.shields],
  ];
  for (const [label, name, researched] of parts) {
    if (!name) return `${label} missing from design`;
    if (!(researched ?? []).includes(name)) return `${label} ${name} not researched`;
  }
  if (design.hullSize.name !== BUILDABLE_SHIP_DESIGN_HULL) {
    return `Only ${BUILDABLE_SHIP_DESIGN_HULL} hulls can be built`;
  }
  return null;
}

// listConstructionShipDesigns returns every built-in and player design (no
// per-hull or slot cap), grouped by hull in first-seen order with built-ins
// before custom designs, each annotated with why it cannot be queued, if so.
export function listConstructionShipDesigns(
  catalogDesigns: ShipDesignViewModel[],
  playerDesigns: ShipDesignViewModel[],
  available: ShipDesignAvailability | null | undefined,
): ConstructionShipDesignEntry[] {
  const seenNames = new Set<string>();
  const byHull = new Map<string, ConstructionShipDesignEntry[]>();
  for (const design of [...catalogDesigns, ...playerDesigns]) {
    if (seenNames.has(design.name)) continue;
    seenNames.add(design.name);
    const hull = design.hullSize.name;
    const group = byHull.get(hull) ?? [];
    group.push({ design, disabledReason: shipDesignDisabledReason(design, available) });
    byHull.set(hull, group);
  }
  const hulls = [...byHull.keys()].sort((a, b) =>
    a === BUILDABLE_SHIP_DESIGN_HULL ? -1 : b === BUILDABLE_SHIP_DESIGN_HULL ? 1 : 0,
  );
  return hulls.flatMap((hull) => byHull.get(hull) ?? []);
}
