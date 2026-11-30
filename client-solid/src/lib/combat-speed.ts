import type { ApiPlayer } from "./types/api";

/**
 * Squares per round a ship moves in a tactical battle, mirroring the server's
 * newTacticalShip: the drive's catalog combat speed (0 counts, floored at 1 so
 * every ship can move) plus the owner's race bonus (Trans-Dimensional +2).
 */
export function battleCombatSpeed(driveCombatSpeed: number, raceBonus = 0): number {
  return Math.max(1, driveCombatSpeed) + raceBonus;
}

/** The race combat-speed bonus of a player, 0 when unknown. */
export function raceCombatSpeedBonus(player: ApiPlayer | undefined | null): number {
  return player?.race?.stats?.combat_speed_bonus ?? 0;
}
