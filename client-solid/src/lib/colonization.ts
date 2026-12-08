import type { ArtificialPlanetCommand, ColonizeCommand } from "./types/commands";
import type { FleetViewModel, GameViewModel } from "./types/domain";
import { isArtificialPlanetTarget, isPlanetSuitableForColonization } from "./utils";

export type ColonizePrompt = {
  fleetId: number;
  starId: number;
  automatic: boolean;
};

function hasColonyShip(fleet: FleetViewModel) {
  return fleet.ships.some((ship) => ship.type === "colony_ship");
}

function isOrbitingColonyShipFleet(fleet: FleetViewModel) {
  return (
    (fleet.turnsRemaining ?? 0) === 0 &&
    !fleet.destinationStarId &&
    hasColonyShip(fleet)
  );
}

function wasTravelling(fleet: FleetViewModel) {
  return (fleet.turnsRemaining ?? 0) > 0 || Boolean(fleet.destinationStarId);
}

export function hasEligibleColonizationPlanet(game: GameViewModel, starId: number) {
  return game.galaxy.stars.some(
    (star) => star.id === starId && star.planets.some(isPlanetSuitableForColonization),
  );
}

/** Find only arrivals observed while advancing a turn, never parked ships on load. */
export function colonyShipArrivalPrompts(
  previousGame: GameViewModel | null,
  nextGame: GameViewModel,
  playerId: number,
): ColonizePrompt[] {
  if (!previousGame) return [];

  const prompts = new Map<number, ColonizePrompt>();
  const addPrompt = (fleet: FleetViewModel | undefined) => {
    if (
      !fleet ||
      fleet.ownerId !== playerId ||
      !isOrbitingColonyShipFleet(fleet) ||
      !hasEligibleColonizationPlanet(nextGame, fleet.starId)
    ) {
      return;
    }
    if (!prompts.has(fleet.id)) {
      prompts.set(fleet.id, { fleetId: fleet.id, starId: fleet.starId, automatic: true });
    }
  };

  for (const event of nextGame.turnEvents ?? []) {
    if (event.owner !== playerId || event.kind !== "arrival" || event.star_id == null) {
      continue;
    }
    const previousFleet = event.fleet_id == null
      ? undefined
      : previousGame.fleets.find((fleet) => fleet.id === event.fleet_id);
    const eventFleet = event.fleet_id == null
      ? undefined
      : nextGame.fleets.find((fleet) => fleet.id === event.fleet_id);

    // A non-colony arrival must not prompt merely because it merged with a
    // colony ship already in orbit. If the arriving fleet is unknown, only a
    // surviving event fleet provides enough ship information to be certain.
    if (previousFleet) {
      if (previousFleet.ownerId !== playerId || !hasColonyShip(previousFleet)) continue;
    } else if (!eventFleet || !hasColonyShip(eventFleet)) {
      continue;
    }

    // The event fleet may have merged away. Resolve the surviving orbit fleet
    // by owner and star, which is also the fleet that must receive the order.
    addPrompt(
      eventFleet && isOrbitingColonyShipFleet(eventFleet)
        ? eventFleet
        : nextGame.fleets.find(
            (fleet) => fleet.ownerId === playerId && fleet.starId === event.star_id,
          ),
    );
  }

  // Fallback for servers or fixtures without arrival events. Requiring a
  // previously travelling fleet avoids prompting for newly built or parked ships.
  for (const fleet of nextGame.fleets) {
    if (fleet.ownerId !== playerId || !isOrbitingColonyShipFleet(fleet)) continue;
    const previousFleet = previousGame.fleets.find((candidate) => candidate.id === fleet.id);
    if (previousFleet && hasColonyShip(previousFleet) && wasTravelling(previousFleet)) {
      addPrompt(fleet);
    }
  }

  return [...prompts.values()];
}

function planetById(game: GameViewModel, planetId: number) {
  for (const star of game.galaxy.stars) {
    const planet = star.planets.find((candidate) => candidate.id === planetId);
    if (planet) return planet;
  }
  return undefined;
}

/**
 * Colony Bases the server still holds for this player that have no queued
 * target yet. Built from the loaded game, so the prompt survives Close and reloads.
 */
export function readyColonyBasePlanets(
  game: GameViewModel | null,
  playerId: number,
  colonizeCommands: ColonizeCommand[] = [],
): number[] {
  if (!game || game.turnStatus?.readyPlayerIds.includes(playerId)) return [];
  const queuedTargets = new Set(colonizeCommands.map((command) => command.planet_id));
  const ready = (game.pendingColonyBases[playerId] ?? []).filter((planetId) => {
    const source = planetById(game, planetId);
    return (
      source != null &&
      source.owner === playerId &&
      game.galaxy.stars.some((star) =>
        star.id === source.parentStar && star.planets.some((planet) =>
          !queuedTargets.has(planet.id) && isPlanetSuitableForColonization(planet),
        ),
      )
    );
  });
  // A base-only colonize order consumes the newest base in the target's system,
  // matching the server's choice.
  for (const command of colonizeCommands) {
    if (command.fleet_id != null) continue;
    const targetStar = planetById(game, command.planet_id)?.parentStar;
    for (let index = ready.length - 1; index >= 0; index--) {
      if (planetById(game, ready[index])?.parentStar === targetStar) {
        ready.splice(index, 1);
        break;
      }
    }
  }
  return ready;
}

/** Completed Artificial Planet Constructions still waiting for a target. */
export function readyArtificialPlanetSources(
  game: GameViewModel | null,
  playerId: number,
  artificialPlanetCommands: ArtificialPlanetCommand[] = [],
): number[] {
  if (!game || game.turnStatus?.readyPlayerIds.includes(playerId)) return [];
  const queued = new Set(artificialPlanetCommands.map((command) => command.source_planet_id));
  return (game.pendingArtificialPlanets[playerId] ?? []).filter((planetId) => {
    if (queued.has(planetId)) return false;
    const source = planetById(game, planetId);
    if (!source || source.owner !== playerId) return false;
    const star = game.galaxy.stars.find((candidate) => candidate.id === source.parentStar);
    return Boolean(star?.planets.some(isArtificialPlanetTarget));
  });
}
