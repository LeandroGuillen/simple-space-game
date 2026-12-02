import { MemoryRouter, Route } from "@solidjs/router";
import { cleanup, render } from "@solidjs/testing-library";
import { afterEach, describe, expect, it } from "vitest";

import { DiplomacyContacts } from "../../components/DiplomacyContacts";
import { InvasionReportPanel } from "../../components/InvasionReportPanel";
import { screenTitleForPath } from "../document-title";
import * as diplomacy from "../diplomacy";
import { canDeclareWar, diplomacyBadgeCount, diplomacyContacts, empireName, incomingWarDeclarationsThisTurn, newContactsThisTurn } from "../diplomacy";
import { groupTurnEvents, turnEventHref } from "../turn-report";
import type { ApiInvasionReport, ApiTurnEvent } from "../types/api";
import type { GameViewModel } from "../types/domain";

afterEach(cleanup);

function sampleGame(): GameViewModel {
  return {
    id: "g",
    currentTurn: 3501.2,
    galaxy: { stars: [{ id: 4, name: "Vega", planets: [] }, { id: 9, name: "Rigel", planets: [] }] },
    players: [
      {
        id: 1, name: "Ada", color: "#fff", raceName: "Human", raceGovernment: "Dictatorship",
        contacts: [
          { playerId: 3, metTurn: 3500.4, starId: 9, relation: 0 },
          { playerId: 2, metTurn: 3501.1, starId: 4, relation: 0 },
          { playerId: 4, metTurn: 3501.1, starId: 4, relation: 0, atWar: true, warSince: 3501.2 },
        ],
      },
      { id: 2, name: "Zorg", color: "#f00", raceName: "Mrrshan", raceGovernment: "Feudal", eliminated: true, contacts: [] },
      { id: 3, name: "Kree", color: "#0f0", raceName: "Psilon", raceGovernment: "Democracy", contacts: [] },
      { id: 4, name: "Vosk", color: "#00f", raceName: "Klackon", raceGovernment: "Unification", contacts: [] },
    ],
    fleets: [],
  } as unknown as GameViewModel;
}

function renderContacts(
  game: GameViewModel,
  options: { queued?: number[]; onDeclareWar?: (id: number) => void; onCancelDeclareWar?: (id: number) => void } = {},
) {
  const rows = diplomacyContacts(game, 1);
  const extra = {
    queuedWarIds: options.queued ?? [],
    onDeclareWar: options.onDeclareWar ?? (() => {}),
    onCancelDeclareWar: options.onCancelDeclareWar ?? (() => {}),
  };
  return render(() => (
    <MemoryRouter>
      <Route path="/" component={() => <DiplomacyContacts rows={rows} {...extra} />} />
    </MemoryRouter>
  ));
}

function cells(view: ReturnType<typeof render>, column: number) {
  return view.getAllByRole("row").slice(1).map((row) => row.querySelectorAll("td")[column]?.textContent);
}

function declareButtons(view: ReturnType<typeof render>) {
  return view.getAllByRole("row").slice(1).map((row) => {
    const button = Array.from(row.querySelectorAll("button")).find((b) => /declare war|war queued/i.test(b.textContent ?? ""));
    return button as HTMLButtonElement | undefined;
  });
}

describe("diplomacy contacts", () => {
  it("lists contacted empires in first-contact order with relation 0", () => {
    const rows = diplomacyContacts(sampleGame(), 1);
    expect(rows.map((row) => [row.playerId, row.name, row.relation, row.starName])).toEqual([
      [3, "Kree", 0, "Rigel"],
      [2, "Zorg", 0, "Vega"],
      [4, "Vosk", 0, "Vega"],
    ]);
    expect(rows[1]?.eliminated).toBe(true);
  });

  it("lists nobody when the player has no contacts (old saves)", () => {
    const game = sampleGame();
    expect(diplomacyContacts(game, 2)).toEqual([]);
    expect(diplomacyContacts(null, 1)).toEqual([]);
  });

  it("shows the real status: no treaty, at war, or eliminated", () => {
    const view = renderContacts(sampleGame());
    const table = view.getByRole("table", { name: "Contacts" });
    expect(table.textContent).toContain("Kree");
    expect(cells(view, 3)).toEqual(["No treaty", "Eliminated", "At war"]);
    expect(cells(view, 4)).toEqual(["0", "0", "0"]);
  });

  it("shows Eliminated, not At war, for an eliminated empire still flagged at war", () => {
    const game = sampleGame();
    game.players[0]!.contacts[1] = { ...game.players[0]!.contacts[1]!, atWar: true };
    const view = renderContacts(game);
    expect(cells(view, 3)).toEqual(["No treaty", "Eliminated", "At war"]);
    expect(declareButtons(view)[1]?.disabled).toBe(true);
  });

  it("offers Declare War only for a contacted empire at peace", () => {
    const declared: number[] = [];
    const view = renderContacts(sampleGame(), { onDeclareWar: (id) => declared.push(id) });
    const buttons = declareButtons(view);
    expect(buttons.map((button) => button?.textContent)).toEqual(["Declare War", "Declare War", "Declare War"]);
    expect(buttons.map((button) => button?.disabled)).toEqual([false, true, true]);
    buttons[0]!.click();
    expect(declared).toEqual([3]);
  });

  it("disables a second declaration once war is queued this turn and lets it be cancelled", () => {
    const cancelled: number[] = [];
    const view = renderContacts(sampleGame(), { queued: [3], onCancelDeclareWar: (id) => cancelled.push(id) });
    const button = declareButtons(view)[0]!;
    expect(button.disabled).toBe(true);
    expect(button.textContent).toBe("War queued");
    view.getByRole("button", { name: "Cancel" }).click();
    expect(cancelled).toEqual([3]);
  });

  it("can declare only on contacted, non-eliminated empires not already at war", () => {
    const rows = diplomacyContacts(sampleGame(), 1);
    expect(rows.map((row) => row.status)).toEqual(["No treaty", "Eliminated", "At war"]);
    expect(rows.map((row) => canDeclareWar(row, []))).toEqual([true, false, false]);
    expect(canDeclareWar(rows[0]!, [3])).toBe(false);
  });

  it("shows an empty state before first contact", () => {
    const game = sampleGame();
    game.players[0]!.contacts = [];
    const view = renderContacts(game);
    expect(view.queryByRole("table")).toBeNull();
    expect(view.getByText(/not met any other empire/)).toBeTruthy();
  });
});

describe("first contact events", () => {
  const events: ApiTurnEvent[] = [
    { owner: 1, kind: "first_contact", text: "First contact with Zorg at Vega", star_id: 4 },
    { owner: 1, kind: "arrival", text: "Fleet 3 arrived at Vega", star_id: 4, fleet_id: 3 },
    { owner: 2, kind: "first_contact", text: "First contact with Ada at Vega", star_id: 4 },
  ];

  it("counts the current player's new contacts for the nav badge", () => {
    expect(newContactsThisTurn(events, 1)).toBe(1);
    expect(newContactsThisTurn(events, 3)).toBe(0);
    expect(newContactsThisTurn(undefined, 1)).toBe(0);
  });

  it("counts incoming declarations of war (not the viewer's own) for the nav badge", () => {
    const wars: ApiTurnEvent[] = [
      ...events,
      { owner: 1, kind: "declared_war", text: "Zorg declared war on you", cause: "declared", actor_id: 2, other_id: 2 },
      { owner: 1, kind: "declared_war", text: "War with Kree: both empires declared war", cause: "mutual", other_id: 3 },
      { owner: 1, kind: "declared_war", text: "War with Vosk: your fleets clashed at Vega", star_id: 4, cause: "automatic", other_id: 4 },
      { owner: 1, kind: "declared_war", text: "You declared war on Zorg", cause: "declared", actor_id: 1, other_id: 2 },
      { owner: 1, kind: "declare_war_failed", text: "Your declaration of war on Zorg could not be applied" },
      { owner: 3, kind: "declared_war", text: "Ada declared war on you", cause: "declared", actor_id: 1, other_id: 1 },
    ];
    expect(incomingWarDeclarationsThisTurn(wars, 1)).toBe(3);
    expect(incomingWarDeclarationsThisTurn(wars, 3)).toBe(1);
    expect(incomingWarDeclarationsThisTurn(undefined, 1)).toBe(0);
    expect(newContactsThisTurn(wars, 1)).toBe(1);
    expect(diplomacyBadgeCount(wars, 1)).toBe(4);
    expect(diplomacyBadgeCount(events, 1)).toBe(1);
    expect(diplomacyBadgeCount(undefined, 1)).toBe(0);
  });

  it("counts declarations of war from structured fields, whatever the report text says", () => {
    const structured: ApiTurnEvent[] = [
      { owner: 1, kind: "declared_war", text: "", cause: "declared", actor_id: 2, other_id: 2 },
      { owner: 1, kind: "declared_war", text: "You declared war on Zorg", cause: "mutual", other_id: 3 },
      { owner: 1, kind: "declared_war", text: "You declared war on Vosk", cause: "automatic", other_id: 4 },
      { owner: 1, kind: "declared_war", text: "Zorg declared war on you", cause: "declared", actor_id: 1, other_id: 2 },
    ];
    expect(incomingWarDeclarationsThisTurn(structured, 1)).toBe(3);
    expect(diplomacyBadgeCount(structured, 1)).toBe(3);
    // Rewording an event does not change the count.
    const reworded = structured.map((event) => ({ ...event, text: "Something happened" }));
    expect(incomingWarDeclarationsThisTurn(reworded, 1)).toBe(3);
    // Events without structured fields (older saves) are not counted from their wording.
    expect(incomingWarDeclarationsThisTurn([{ owner: 1, kind: "declared_war", text: "Zorg declared war on you" }], 1)).toBe(0);
  });

  it("groups a declaration of war that could not be applied under Diplomacy", () => {
    const failed: ApiTurnEvent = { owner: 1, kind: "declare_war_failed", text: "Your declaration of war on Zorg could not be applied" };
    expect(groupTurnEvents([failed]).map((group) => group.label)).toEqual(["Diplomacy"]);
    expect(turnEventHref(failed)).toBe("/diplomacy");
  });

  it("groups first contact under Diplomacy and links to the Diplomacy screen", () => {
    const groups = groupTurnEvents(events.filter((event) => event.owner === 1));
    expect(groups.map((group) => group.label)).toEqual(["Fleets & combat", "Diplomacy"]);
    expect(turnEventHref(events[0]!)).toBe("/diplomacy");
  });

  it("groups declarations of war under Diplomacy and links to the Diplomacy screen", () => {
    const war: ApiTurnEvent = { owner: 1, kind: "declared_war", text: "Zorg declared war on you" };
    const groups = groupTurnEvents([war, events[1]!]);
    expect(groups.map((group) => [group.label, group.events.length])).toEqual([["Fleets & combat", 1], ["Diplomacy", 1]]);
    expect(turnEventHref(war)).toBe("/diplomacy");
  });

  it("titles the Diplomacy screen", () => {
    expect(screenTitleForPath("/diplomacy")).toBe("Diplomacy");
  });
});

describe("unmet empires", () => {
  const players = [{ id: 1, name: "Ada" }, { id: 3, name: "Kree" }];

  it("labels an owner missing from the visible players as an unknown empire", () => {
    expect(empireName(players, 3)).toBe("Kree");
    expect(empireName(players, 7)).toBe("Unknown empire");
    expect(empireName(undefined, 7)).toBe("Unknown empire");
  });

  it("does not show an unmet empire's id in invasion reports", () => {
    const report = {
      id: 1, turn: 3501, planet_id: 5, planet_name: "Terra", x: 0, y: 0,
      attacker_owner_id: 7, defender_owner_id: 1, success: false, planet_captured: false,
      rounds: [], initial_attacker: {}, initial_defender: {}, surviving_units: {},
    } as unknown as ApiInvasionReport;
    const view = render(() => (
      <InvasionReportPanel reports={[report]} playerId={1} playerNames={new Map([[1, "Ada"]])} />
    ));
    expect(view.container.textContent).toContain("Unknown empire attacked");
    expect(view.container.textContent).not.toContain("Player 7");
  });
});

// Peace (slice 4). The helpers are read through the module namespace so this
// file still runs against code that predates them and fails by behavior.
type PeaceKind = "offerPeace" | "acceptPeace" | "rejectPeace";

function peaceGame(): GameViewModel {
  const game = sampleGame();
  game.players.push({ id: 5, name: "Tal", color: "#0ff", raceName: "Bulrathi", raceGovernment: "Democracy", contacts: [] } as never);
  game.players[0]!.contacts = [
    { playerId: 3, metTurn: 3500.4, starId: 9, relation: 10, atWar: false, warSince: 0, peaceTreaty: true, relationBreakdown: { war: 0, recentBattles: 0, peaceTreaty: 10, trade: 0, nonAggression: 0 } },
    { playerId: 2, metTurn: 3501.1, starId: 4, relation: 0, atWar: true, warSince: 3501.1, peaceTreaty: false, peaceOfferReceived: true },
    { playerId: 4, metTurn: 3501.1, starId: 4, relation: -60, atWar: true, warSince: 3501.2, peaceTreaty: false, relationBreakdown: { war: -40, recentBattles: -20, peaceTreaty: 0, trade: 0, nonAggression: 0 } },
    { playerId: 5, metTurn: 3501.1, starId: 4, relation: -40, atWar: true, warSince: 3501.0, peaceTreaty: false, peaceOfferReceived: true },
  ] as never;
  return game;
}

function renderPeace(
  game: GameViewModel,
  options: { queued?: Partial<Record<PeaceKind, number[]>>; onPeaceOrder?: (kind: PeaceKind, id: number) => void } = {},
) {
  const rows = diplomacyContacts(game, 1);
  const extra = {
    queuedWarIds: [],
    onDeclareWar: () => {},
    onCancelDeclareWar: () => {},
    queuedPeace: (id: number) =>
      (Object.entries(options.queued ?? {}) as [PeaceKind, number[]][]).find(([, ids]) => ids.includes(id))?.[0] ?? null,
    onPeaceOrder: options.onPeaceOrder ?? (() => {}),
    onCancelPeaceOrder: () => {},
  };
  return render(() => (
    <MemoryRouter>
      <Route path="/" component={() => <DiplomacyContacts rows={rows} {...(extra as object)} />} />
    </MemoryRouter>
  ));
}

function rowFor(view: ReturnType<typeof render>, playerId: number): HTMLTableRowElement {
  return view.container.querySelector(`tr[data-player-id="${playerId}"]`) as HTMLTableRowElement;
}

function buttonIn(row: HTMLElement, label: RegExp): HTMLButtonElement | undefined {
  return Array.from(row.querySelectorAll("button")).find((b) => label.test(b.textContent ?? "")) as HTMLButtonElement | undefined;
}

describe("peace", () => {
  it("shows a truthful status: No treaty, Peace, At war or Eliminated", () => {
    const game = peaceGame();
    game.players[0]!.contacts.push({ playerId: 6, metTurn: 3501, starId: 4, relation: 0, atWar: false, warSince: 0, peaceTreaty: false } as never);
    game.players.push({ id: 6, name: "Nox", color: "#888", contacts: [] } as never);
    const rows = diplomacyContacts(game, 1);
    expect(rows.map((row) => [row.name, row.status])).toEqual([
      ["Kree", "Peace"],
      ["Zorg", "Eliminated"],
      ["Vosk", "At war"],
      ["Tal", "At war"],
      ["Nox", "No treaty"],
    ]);
    const view = renderPeace(game);
    expect(cells(view, 3)).toEqual(["Peace", "Eliminated", "At war", "At war", "No treaty"]);
  });

  it("explains a No treaty status with a tooltip that other statuses do not use", () => {
    const tooltip = "Fleets that meet will fight and war is declared automatically.";
    const game = peaceGame();
    game.players[0]!.contacts.push({ playerId: 6, metTurn: 3501, starId: 4, relation: 0, atWar: false, warSince: 0, peaceTreaty: false } as never);
    game.players.push({ id: 6, name: "Nox", color: "#888", contacts: [] } as never);
    const view = renderPeace(game);
    const statusCell = (playerId: number) => rowFor(view, playerId).querySelectorAll("td")[3]!;
    expect(statusCell(6).textContent).toBe("No treaty");
    expect(statusCell(6).getAttribute("title")).toBe(tooltip);
    expect(statusCell(3).textContent).toBe("Peace");
    expect(statusCell(4).textContent).toBe("At war");
    expect(statusCell(2).textContent).toBe("Eliminated");
    for (const id of [3, 4, 2]) expect(statusCell(id).getAttribute("title")).not.toBe(tooltip);
  });

  it("shows the relation and its modifiers on each row", () => {
    const view = renderPeace(peaceGame());
    expect(cells(view, 4)).toEqual(["10", "0", "-60", "-40"]);
    const vosk = view.getByRole("list", { name: "Relation modifiers with Vosk" });
    expect(Array.from(vosk.querySelectorAll("li")).map((li) => li.textContent)).toEqual([
      "War -40",
      "Recent battles -20",
      "Peace treaty 0",
      "Trade treaty 0",
      "Non-aggression pact 0",
    ]);
    expect(view.getByRole("list", { name: "Relation modifiers with Kree" }).textContent).toContain("Peace treaty +10");
  });

  it("offers peace only to an empire at war without a pending offer", () => {
    const offered: [PeaceKind, number][] = [];
    const view = renderPeace(peaceGame(), { onPeaceOrder: (kind, id) => offered.push([kind, id]) });
    expect(buttonIn(rowFor(view, 3), /offer peace/i)?.disabled).toBe(true); // treaty
    expect(buttonIn(rowFor(view, 4), /offer peace/i)?.disabled).toBe(false); // at war
    expect(buttonIn(rowFor(view, 2), /offer peace|accept/i)?.disabled).toBe(true); // eliminated
    buttonIn(rowFor(view, 4), /offer peace/i)!.click();
    expect(offered).toEqual([["offerPeace", 4]]);

    const queued = renderPeace(peaceGame(), { queued: { offerPeace: [4] } });
    const button = buttonIn(rowFor(queued, 4), /peace offer queued/i);
    expect(button?.disabled).toBe(true);
  });

  it("disables Offer Peace while the viewer's own offer is pending", () => {
    const game = peaceGame();
    (game.players[0]!.contacts[2] as { peaceOfferSent?: boolean }).peaceOfferSent = true;
    const view = renderPeace(game);
    const button = buttonIn(rowFor(view, 4), /peace offered/i);
    expect(button?.disabled).toBe(true);
  });

  it("shows Accept and Reject for an incoming pending peace offer", () => {
    const orders: [PeaceKind, number][] = [];
    const view = renderPeace(peaceGame(), { onPeaceOrder: (kind, id) => orders.push([kind, id]) });
    const tal = rowFor(view, 5);
    expect(tal.textContent).toContain("Offers peace");
    expect(buttonIn(tal, /offer peace/i)).toBeUndefined();
    buttonIn(tal, /^accept$/i)!.click();
    buttonIn(tal, /^reject$/i)!.click();
    expect(orders).toEqual([["acceptPeace", 5], ["rejectPeace", 5]]);
    // The eliminated empire's leftover offer shows no actions.
    expect(buttonIn(rowFor(view, 2), /^accept$/i)).toBeUndefined();
    expect(rowFor(view, 2).textContent).not.toContain("Offers peace");
  });

  it("counts incoming pending peace offers in the Diplomacy badge", () => {
    const game = peaceGame();
    // Tal's offer counts; Zorg's is from an eliminated empire and does not.
    expect(diplomacyBadgeCount([], 1, game)).toBe(1);
    expect(diplomacyBadgeCount([{ owner: 1, kind: "first_contact", text: "First contact with Tal at Vega" }], 1, game)).toBe(2);
    expect(diplomacyBadgeCount([], 3, game)).toBe(0);
  });

  it("groups peace events under Diplomacy and links them to the Diplomacy screen", () => {
    for (const kind of ["peace_offered", "peace_treaty", "peace_rejected", "peace_failed"]) {
      const event: ApiTurnEvent = { owner: 1, kind, text: "Peace" };
      expect(groupTurnEvents([event]).map((group) => group.label)).toEqual(["Diplomacy"]);
      expect(turnEventHref(event)).toBe("/diplomacy");
    }
  });

  it("finds the queued peace order for an empire", () => {
    const queuedPeaceOrder = (diplomacy as Record<string, unknown>).queuedPeaceOrder as
      | ((commands: object, id: number) => string | null)
      | undefined;
    expect(typeof queuedPeaceOrder).toBe("function");
    expect(queuedPeaceOrder!({ acceptPeace: [{ player_id: 5 }] }, 5)).toBe("acceptPeace");
    expect(queuedPeaceOrder!({ acceptPeace: [{ player_id: 5 }] }, 4)).toBeNull();
  });
});
