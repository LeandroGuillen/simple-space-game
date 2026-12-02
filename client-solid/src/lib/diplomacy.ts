import type { ApiTurnEvent } from "./types/api";
import type { PeaceOrderKind, PendingCommands } from "./types/commands";
import type { GameViewModel, RelationBreakdown } from "./types/domain";

export const PEACE_ORDER_KINDS: readonly PeaceOrderKind[] = ["offerPeace", "acceptPeace", "rejectPeace"];

/** The peace order queued this turn for an empire, if any. */
export function queuedPeaceOrder(commands: Partial<PendingCommands>, playerId: number): PeaceOrderKind | null {
  return PEACE_ORDER_KINDS.find((kind) => (commands[kind] ?? []).some((command) => command.player_id === playerId)) ?? null;
}

export const FIRST_CONTACT_EVENT = "first_contact";
export const DECLARED_WAR_EVENT = "declared_war";
/** A declaration of war that was valid at submit but could not be applied when the turn resolved. */
export const DECLARE_WAR_FAILED_EVENT = "declare_war_failed";

/** Label for an empire the viewer has not met (never its real name or id). */
export const UNKNOWN_EMPIRE = "Unknown empire";

/**
 * Truthful contact status: "No treaty" (the default: met, no treaty, not at
 * war), "Peace" (an accepted peace treaty in force), "At war" or "Eliminated".
 */
export type DiplomacyStatus = "No treaty" | "Peace" | "At war" | "Eliminated";

/** Tooltip on a "No treaty" status: without a treaty, meeting fleets fight. */
export const NO_TREATY_TOOLTIP = "Fleets that meet will fight and war is declared automatically.";

/** Tooltip for a Status cell, if any (only "No treaty" has one). */
export function diplomacyStatusTooltip(status: DiplomacyStatus): string | undefined {
  return status === "No treaty" ? NO_TREATY_TOOLTIP : undefined;
}

/** One line of the relation breakdown shown on a Diplomacy row. */
export type RelationModifierRow = { label: string; value: number };

export type DiplomacyContactRow = {
  playerId: number;
  name: string;
  color: string;
  raceName: string;
  government: string;
  eliminated: boolean;
  atWar: boolean;
  peaceTreaty: boolean;
  /** The viewer's peace offer to this empire awaits their answer. */
  peaceOfferSent: boolean;
  /** This empire offered the viewer peace: Accept or Reject it. */
  peaceOfferReceived: boolean;
  status: DiplomacyStatus;
  relation: number;
  relationBreakdown: RelationModifierRow[];
  metTurn: number;
  starId: number;
  starName: string;
};

/**
 * Rows for the empires the viewing player has met, in first-contact order.
 * Uncontacted empires are never listed (the server also omits them).
 */
export function diplomacyContacts(game: GameViewModel | null | undefined, playerId: number): DiplomacyContactRow[] {
  const me = game?.players.find((player) => player.id === playerId);
  if (!game || !me) return [];
  const starNames = new Map(game.galaxy.stars.map((star) => [star.id, star.name]));
  return (me.contacts ?? []).map((contact) => {
    const rival = game.players.find((player) => player.id === contact.playerId);
    const eliminated = rival?.eliminated ?? false;
    const atWar = !eliminated && (contact.atWar ?? false);
    const peaceTreaty = !eliminated && !atWar && (contact.peaceTreaty ?? false);
    const pending = !eliminated && atWar;
    return {
      playerId: contact.playerId,
      name: rival?.name || UNKNOWN_EMPIRE,
      color: rival?.color ?? "var(--text-mute)",
      raceName: rival?.raceName ?? "Unknown",
      government: rival?.raceGovernment ?? "Unknown",
      eliminated,
      atWar,
      peaceTreaty,
      peaceOfferSent: pending && (contact.peaceOfferSent ?? false),
      peaceOfferReceived: pending && (contact.peaceOfferReceived ?? false),
      status: eliminated ? "Eliminated" : atWar ? "At war" : peaceTreaty ? "Peace" : "No treaty",
      relation: contact.relation ?? 0,
      relationBreakdown: relationModifiers(contact.relationBreakdown),
      metTurn: contact.metTurn,
      starId: contact.starId,
      starName: (contact.starId && starNames.get(contact.starId)) || "",
    };
  });
}

/**
 * Whether the viewer can queue a declaration of war on this contact: not
 * eliminated, not already at war, and not already queued this turn.
 */
export function canDeclareWar(row: DiplomacyContactRow, queuedPlayerIds: readonly number[]): boolean {
  return !row.eliminated && !row.atWar && !queuedPlayerIds.includes(row.playerId);
}

/**
 * Relation modifiers, in a fixed order: war -40, -10 per battle between the
 * empires in the last 5 turns, peace treaty +10. Trade (+15) and
 * non-aggression (+10) treaties are not available, so they always show 0.
 */
export function relationModifiers(breakdown: Partial<RelationBreakdown> | null | undefined): RelationModifierRow[] {
  return [
    { label: "War", value: breakdown?.war ?? 0 },
    { label: "Recent battles", value: breakdown?.recentBattles ?? 0 },
    { label: "Peace treaty", value: breakdown?.peaceTreaty ?? 0 },
    { label: "Trade treaty", value: breakdown?.trade ?? 0 },
    { label: "Non-aggression pact", value: breakdown?.nonAggression ?? 0 },
  ];
}

/** Signed display of a relation value ("+10", "-40", "0"). */
export function formatRelation(value: number): string {
  return value > 0 ? `+${value}` : `${value}`;
}

/**
 * Whether the viewer can queue Offer Peace to this contact: at war, not
 * eliminated, no offer pending either way and not already queued this turn.
 * (Being at war implies there is no peace treaty.)
 */
export function canOfferPeace(row: DiplomacyContactRow, queuedPlayerIds: readonly number[]): boolean {
  return (
    !row.eliminated &&
    row.atWar &&
    !row.peaceTreaty &&
    !row.peaceOfferSent &&
    !row.peaceOfferReceived &&
    !queuedPlayerIds.includes(row.playerId)
  );
}

/** Empires with a pending peace offer to the viewer, awaiting Accept or Reject. */
export function incomingPeaceOffers(game: GameViewModel | null | undefined, playerId: number): number {
  return diplomacyContacts(game, playerId).filter((row) => row.peaceOfferReceived).length;
}

/**
 * Whether viewer has a peace treaty in effect with otherId (which blocks
 * battles and invasions until war is declared again).
 */
export function hasPeaceTreaty(game: GameViewModel | null | undefined, viewerId: number, otherId: number): boolean {
  const me = game?.players.find((player) => player.id === viewerId);
  const contact = me?.contacts?.find((entry) => entry.playerId === otherId);
  return Boolean(contact?.peaceTreaty && !contact.atWar);
}

export type InvasionChoice<P> = {
  /** The rival colony an Invade order would target, or null when none may be invaded. */
  target: P | null;
  /** Why Invade is disabled (a peace treaty), or null when it is available. */
  blockedReason: string | null;
};

/**
 * Picks the rival colony at a star that Invade would target. Colonies of an
 * empire with a peace treaty are skipped; when they are the only rival
 * colonies, Invade is blocked with an explanation. Without a treaty Invade is
 * available even when not at war: the landing declares war automatically.
 */
export function invasionChoice<P extends { owner: number }>(
  game: GameViewModel | null | undefined,
  viewerId: number,
  planets: readonly P[],
): InvasionChoice<P> {
  const rivals = planets.filter((planet) => planet.owner !== 0 && planet.owner !== viewerId);
  const target = rivals.find((planet) => !hasPeaceTreaty(game, viewerId, planet.owner)) ?? null;
  if (target || rivals.length === 0) {
    return { target, blockedReason: null };
  }
  const name = empireName(game?.players, rivals[0]!.owner);
  return { target: null, blockedReason: `Peace treaty with ${name}: declare war before invading.` };
}

/**
 * Player-facing name for an owner id. Owners missing from the visible player
 * list are empires the viewer has not met, shown neutrally.
 */
export function empireName(players: readonly { id: number; name: string }[] | null | undefined, ownerId: number): string {
  return (players ?? []).find((player) => player.id === ownerId)?.name || UNKNOWN_EMPIRE;
}

/** Number of empires first met in the most recently resolved turn. */
export function newContactsThisTurn(events: ApiTurnEvent[] | null | undefined, playerId: number): number {
  return (events ?? []).filter((event) => event.owner === playerId && event.kind === FIRST_CONTACT_EVENT).length;
}

/**
 * Whether a declared_war event tells the viewer that war was declared on
 * them: another empire declared, both declared (mutual), or a fight or
 * invasion declared it automatically. Decided from the structured cause and
 * actor_id only (never the report text); events without a cause (older
 * saves) do not count.
 */
export function isIncomingWarDeclaration(event: ApiTurnEvent, playerId: number): boolean {
  if (event.owner !== playerId || event.kind !== DECLARED_WAR_EVENT) return false;
  switch (event.cause) {
    case "mutual":
    case "automatic":
      return true;
    case "declared":
      return Boolean(event.actor_id) && event.actor_id !== playerId;
    default:
      return false;
  }
}

/**
 * Number of declarations of war against the viewer in the most recently
 * resolved turn (see isIncomingWarDeclaration). The viewer's own declaration
 * is not counted.
 */
export function incomingWarDeclarationsThisTurn(events: ApiTurnEvent[] | null | undefined, playerId: number): number {
  return (events ?? []).filter((event) => isIncomingWarDeclaration(event, playerId)).length;
}

/**
 * Diplomacy nav badge: new contacts and incoming declarations of war this
 * turn, plus incoming peace offers still waiting for an answer.
 */
export function diplomacyBadgeCount(
  events: ApiTurnEvent[] | null | undefined,
  playerId: number,
  game?: GameViewModel | null,
): number {
  return newContactsThisTurn(events, playerId) + incomingWarDeclarationsThisTurn(events, playerId) + incomingPeaceOffers(game, playerId);
}
