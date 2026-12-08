import { cleanup, fireEvent, render, screen, waitFor } from "@solidjs/testing-library";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import App from "../../App";
import type { ApiFleet, ApiGame, ApiPlanet, ApiStar, ApiTurnEvent, ApiTurnResponse } from "../../lib/types/api";
import { gameSessionPath } from "../../lib/utils";
import { useAppContext } from "../app-context";

const captured = vi.hoisted(() => ({
  app: undefined as ReturnType<typeof useAppContext> | undefined,
}));

vi.mock("../../routes/GalaxyPage", async () => {
  const { useAppContext } = await import("../app-context");
  return {
    GalaxyPage: () => {
      captured.app = useAppContext();
      return null;
    },
  };
});

vi.mock("../../routes/SetupPage", async () => {
  const { useAppContext } = await import("../app-context");
  return {
    SetupPage: () => {
      captured.app = useAppContext();
      return null;
    },
  };
});

const REPORT_MODE_KEY = "client-solid.turnReportMode";
const SERVER_URL = "http://example.test";

function planet(id: number, starId: number, environment = 0, owner = 0): ApiPlanet {
  return {
    id,
    name: `Planet ${id}`,
    owner,
    parent_star: starId,
    mineral_class: 2,
    size: 4,
    gravity: 2,
    environment,
    population: 0,
    last_turn_pop_growth: 0,
    food: { farmers: 0, produced_per_farmer: 1, produced_per_building: 0 },
    industry: { workers: 0, produced_per_worker: 1, produced_per_building: 0 },
    science: { scientists: 0, produced_per_scientist: 1, produced_per_building: 0 },
    pollution: 0,
    marines: 0,
    armor: 0,
    build_queue: null,
    buildings: null,
    industry_stack: 0,
    build_bucket: 0,
    is_building: false,
  };
}

function star(id: number, name: string, environments: Array<number | { environment: number; owner?: number }> = [0]): ApiStar {
  return {
    id,
    name,
    color: 1,
    x: id * 50,
    y: id * 40,
    planets: environments.map((entry, index) => {
      const environment = typeof entry === "number" ? entry : entry.environment;
      const owner = typeof entry === "number" ? 0 : entry.owner ?? 0;
      const planetId = id * 100 + index + 1;
      const result = planet(planetId, id, environment, owner);
      result.name = `${name} ${index + 1}`;
      return result;
    }),
  };
}

function fleet(
  id: number,
  starId: number,
  options: { turnsRemaining?: number; destinationStarId?: number; ships?: string[] } = {},
): ApiFleet {
  return {
    id,
    owner: 1,
    star_id: starId,
    x: 0,
    y: 0,
    turns_remaining: options.turnsRemaining ?? 0,
    destination_star_id: options.destinationStarId ?? 0,
    total_turns: options.turnsRemaining ? 1 : 0,
    ships: (options.ships ?? ["colony_ship"]).map((type) => ({ type, name: type })),
  };
}

function arrival(fleetId: number, starId: number): ApiTurnEvent {
  return { owner: 1, kind: "arrival", text: `Fleet ${fleetId} arrived`, fleet_id: fleetId, star_id: starId };
}

function game(options: {
  id?: string;
  turn?: number;
  fleets?: ApiFleet[];
  stars?: ApiStar[];
  events?: ApiTurnEvent[];
  pendingColonyBases?: Record<number, number[]>;
  pendingColonyShips?: Record<number, number[]>;
  pendingArtificialPlanets?: Record<number, number[]>;
} = {}): ApiGame {
  return {
    id: options.id ?? "g",
    current_turn: options.turn ?? 1,
    galaxy: {
      width: 600,
      height: 400,
      stars: options.stars ?? [star(1, "Alpha"), star(2, "Beta"), star(3, "Gamma"), star(4, "Delta")],
    },
    players: [{ id: 1, name: "Ada", color: "#FFFFFF", race: { id: 1, name: "Human" }, available: { buildings: [] } }],
    fleets: options.fleets ?? [],
    turn_events: options.events ?? [],
    pending_colony_bases: options.pendingColonyBases ?? {},
    pending_colony_ships: options.pendingColonyShips ?? {},
    pending_artificial_planets: options.pendingArtificialPlanets ?? {},
    resources: {
      ship_parts: { hull_sizes: [], drives: [], armors: [], computers: [], fuel_cells: [], shields: [] },
    },
  };
}

class FakeWebSocket {
  static latest: FakeWebSocket;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onerror: (() => void) | null = null;
  url: string;
  constructor(url: string) {
    this.url = url;
    FakeWebSocket.latest = this;
  }
  close() {}
}

async function setup(initialGame: ApiGame, turnResponse?: ApiTurnResponse) {
  const games = new Map<string, ApiGame>([[initialGame.id, initialGame], ["other", game({ id: "other" })]]);
  vi.stubGlobal("fetch", vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    let body: unknown;
    if (url.endsWith("/status")) {
      body = { ok: true };
    } else if (url.endsWith("/games/player-colors")) {
      body = { max_players: 8, colors: ["#FFFFFF"] };
    } else if (url.endsWith("/games")) {
      body = { game_list: [] };
    } else if (url.endsWith("/turn") && init?.method === "POST") {
      body = turnResponse ?? {
        ok: true,
        advanced: true,
        turn_status: { mode: "simultaneous", ready_player_ids: [], waiting_player_ids: [], required_player_ids: [1] },
      };
    } else {
      const match = url.match(/\/games\/([^/]+)$/);
      if (!match) throw new Error(`Unexpected request: ${init?.method ?? "GET"} ${url}`);
      const selected = games.get(match[1]);
      if (!selected) throw new Error(`Unknown test game: ${match[1]}`);
      body = selected;
    }
    return new Response(JSON.stringify(body), { status: 200, headers: { "content-type": "application/json" } });
  }));

  captured.app = undefined;
  render(() => <App />);
  await waitFor(() => expect(captured.app).toBeDefined());
  const context = captured.app!;
  await context.connect(SERVER_URL);
  await context.joinGame(initialGame.id, 1);
  await waitFor(() => expect(context.state.game?.id).toBe(initialGame.id));
  window.history.pushState(null, "", gameSessionPath(initialGame.id, 1));
  window.dispatchEvent(new PopStateEvent("popstate"));
  await new Promise((resolve) => setTimeout(resolve, 0));

  return {
    context,
    games,
    async advance(nextGame: ApiGame) {
      games.set(nextGame.id, nextGame);
      await context.endTurn();
      await Promise.resolve();
    },
  };
}

beforeEach(() => {
  const values = new Map<string, string>();
  const storage: Storage = {
    get length() { return values.size; },
    clear: () => values.clear(),
    getItem: (key) => values.get(key) ?? null,
    key: (index) => [...values.keys()][index] ?? null,
    removeItem: (key) => { values.delete(key); },
    setItem: (key, value) => { values.set(key, String(value)); },
  };
  vi.stubGlobal("localStorage", storage);
  Object.defineProperty(window, "localStorage", { value: storage, configurable: true });
  window.localStorage.setItem(REPORT_MODE_KEY, "off");
  window.history.replaceState({}, "", "/");
  vi.stubGlobal("WebSocket", FakeWebSocket);
  vi.spyOn(HTMLElement.prototype, "getClientRects").mockReturnValue([{}] as unknown as DOMRectList);
});

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("colony ship arrival prompts", () => {
  it("opens for an arrival, lists every eligible planet, and queues the right fleet command", async () => {
    const initial = game({ fleets: [fleet(11, 1, { turnsRemaining: 1, destinationStarId: 2 })] });
    const { context, advance } = await setup(initial);
    await advance(game({
      turn: 2,
      fleets: [fleet(11, 2)],
      stars: [star(1, "Alpha"), star(2, "Beta", [0, 3, 1, { environment: 0, owner: 2 }])],
      events: [arrival(11, 2)],
    }));

    expect(context.state.showColonizeModal).toBe(true);
    expect(context.state.pendingColonyShipFleets).toEqual([11]);
    await waitFor(() => expect(document.querySelectorAll(".colonize-planet-card.is-eligible")).toHaveLength(2));
    expect(screen.getByRole("heading", { name: "Colony ship arrived at Beta" })).toBeTruthy();
    expect(document.querySelectorAll(".colonize-planet-card")).toHaveLength(4);

    const target = screen.getByText("Beta 2").closest("button");
    expect(target).not.toBeNull();
    fireEvent.click(target!);
    expect(context.state.pendingCommands.colonize).toEqual([{ planet_id: 202, fleet_id: 11 }]);
    expect(context.state.showColonizeModal).toBe(false);
  });

  it("does not prompt without an eligible planet, while travelling, or with a queued colonize command", async () => {
    const initial = game({ fleets: [
      fleet(11, 1, { turnsRemaining: 1, destinationStarId: 2 }),
      fleet(12, 1, { turnsRemaining: 1, destinationStarId: 3 }),
      fleet(13, 1, { turnsRemaining: 1, destinationStarId: 4 }),
    ] });
    const { context, advance } = await setup(initial);
    context.addColonizeCommand({ fleet_id: 13, planet_id: 401 });
    await advance(game({
      turn: 2,
      fleets: [
        fleet(11, 2),
        fleet(12, 1, { turnsRemaining: 1, destinationStarId: 3 }),
        fleet(13, 4),
      ],
      stars: [
        star(1, "Alpha"),
        star(2, "Beta", [1, { environment: 0, owner: 2 }]),
        star(3, "Gamma"),
        star(4, "Delta"),
      ],
      events: [arrival(11, 2), arrival(12, 3), arrival(13, 4)],
    }));

    expect(context.state.showColonizeModal).toBe(false);
    expect(context.state.pendingColonyShipFleets).toEqual([]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it.each(["close button", "Escape", "backdrop"])("cancel via %s suppresses later prompts at the same star", async (method) => {
    const initial = game({ fleets: [fleet(11, 1, { turnsRemaining: 1, destinationStarId: 2 })] });
    const { context, advance } = await setup(initial);
    const arrived = game({ turn: 2, fleets: [fleet(11, 2)], events: [arrival(11, 2)] });
    await advance(arrived);
    expect(context.state.showColonizeModal).toBe(true);
    await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());

    if (method === "close button") {
      fireEvent.click(screen.getByRole("button", { name: "Close" }));
    } else if (method === "Escape") {
      fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    } else {
      const backdrop = document.querySelector(".research-modal-backdrop");
      expect(backdrop).not.toBeNull();
      fireEvent.click(backdrop!);
    }
    expect(context.state.showColonizeModal).toBe(false);
    expect(context.state.pendingCommands.colonize).toEqual([]);
    expect(context.state.game?.fleets[0]?.turnsRemaining).toBe(0);

    await advance(game({
      turn: 3,
      fleets: [fleet(11, 2)],
      stars: [star(1, "Alpha"), star(2, "Beta", [1, 0])],
      events: [],
    }));
    expect(context.state.showColonizeModal).toBe(false);
  });

  it("manual Colonize always reopens and clears cancellation suppression", async () => {
    const initial = game({ fleets: [fleet(11, 1, { turnsRemaining: 1, destinationStarId: 2 })] });
    const { context, advance } = await setup(initial);
    await advance(game({ turn: 2, fleets: [fleet(11, 2)], events: [arrival(11, 2)] }));
    expect(context.state.showColonizeModal).toBe(true);
    context.closeColonizeModal();
    expect(context.state.colonizePromptDismissed).toEqual({ 11: 2 });

    context.beginColonyShipColonization(11);
    expect(context.state.showColonizeModal).toBe(true);
    expect(context.state.pendingColonyShipFleets).toEqual([11]);
    expect(context.state.colonizePromptDismissed).toEqual({});
    context.closeColonizeModal();
    expect(context.state.showColonizeModal).toBe(false);
    expect(context.state.colonizePromptDismissed).toEqual({});
  });

  it("prompts again after travelling to a different eligible system", async () => {
    const initial = game({ fleets: [fleet(11, 1, { turnsRemaining: 1, destinationStarId: 2 })] });
    const { context, advance } = await setup(initial);
    await advance(game({ turn: 2, fleets: [fleet(11, 2)], events: [arrival(11, 2)] }));
    expect(context.state.showColonizeModal).toBe(true);
    context.closeColonizeModal();

    await advance(game({ turn: 3, fleets: [fleet(11, 2, { turnsRemaining: 1, destinationStarId: 3 })] }));
    expect(context.state.showColonizeModal).toBe(false);
    await advance(game({ turn: 4, fleets: [fleet(11, 3)], events: [arrival(11, 3)] }));
    expect(context.state.showColonizeModal).toBe(true);
    expect(context.state.pendingColonyShipFleets).toEqual([11]);
  });

  it("queues several arrivals and advances after both cancellation and selection", async () => {
    const initial = game({ fleets: [
      fleet(11, 1, { turnsRemaining: 1, destinationStarId: 2 }),
      fleet(12, 1, { turnsRemaining: 1, destinationStarId: 3 }),
      fleet(13, 1, { turnsRemaining: 1, destinationStarId: 4 }),
    ] });
    const { context, advance } = await setup(initial);
    await advance(game({
      turn: 2,
      fleets: [fleet(11, 2), fleet(12, 3), fleet(13, 4)],
      events: [arrival(11, 2), arrival(12, 3), arrival(13, 4)],
    }));

    expect(context.state.showColonizeModal).toBe(true);
    expect(context.state.pendingColonyShipFleets).toEqual([11]);
    context.closeColonizeModal();
    expect(context.state.showColonizeModal).toBe(true);
    expect(context.state.pendingColonyShipFleets).toEqual([12]);
    context.selectColonizeTarget(301);
    expect(context.state.pendingCommands.colonize).toEqual([{ planet_id: 301, fleet_id: 12 }]);
    expect(context.state.showColonizeModal).toBe(true);
    expect(context.state.pendingColonyShipFleets).toEqual([13]);
    context.closeColonizeModal();
    expect(context.state.showColonizeModal).toBe(false);
  });

  it("resolves a merged arrival to the surviving owner-and-star orbit fleet", async () => {
    const initial = game({ fleets: [
      fleet(99, 2, { ships: ["scout"] }),
      fleet(11, 1, { turnsRemaining: 1, destinationStarId: 2 }),
    ] });
    const { context, advance } = await setup(initial);
    await advance(game({
      turn: 2,
      fleets: [fleet(99, 2, { ships: ["scout", "colony_ship"] })],
      events: [arrival(11, 2)],
    }));

    expect(context.state.showColonizeModal).toBe(true);
    expect(context.state.pendingColonyShipFleets).toEqual([99]);
    context.selectColonizeTarget(201);
    expect(context.state.pendingCommands.colonize).toEqual([{ planet_id: 201, fleet_id: 99 }]);
  });

  it("does not prompt on load, refresh, or game switch for an already parked ship", async () => {
    const parked = game({ fleets: [fleet(11, 2)], events: [arrival(11, 2)] });
    const { context, games } = await setup(parked);
    expect(context.state.showColonizeModal).toBe(false);
    await context.refreshGame();
    expect(context.state.showColonizeModal).toBe(false);

    games.set("other", game({ id: "other", fleets: [fleet(21, 3)], events: [arrival(21, 3)] }));
    await context.joinGame("other", 1);
    expect(context.state.showColonizeModal).toBe(false);
    expect(context.state.pendingColonyShipFleets).toEqual([]);
  });

  it("waits for the Turn report and never displays both dialogs", async () => {
    window.localStorage.setItem(REPORT_MODE_KEY, "popup");
    const initial = game({ fleets: [fleet(11, 1, { turnsRemaining: 1, destinationStarId: 2 })] });
    const { context, advance } = await setup(initial);
    await advance(game({
      turn: 2,
      fleets: [fleet(11, 2)],
      events: [arrival(11, 2)],
      pendingColonyShips: { 1: [11] },
    }));

    expect(context.state.showColonizeModal).toBe(true);
    await waitFor(() => expect(screen.getByRole("heading", { name: "Turn report" })).toBeTruthy());
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "OK" }));
    expect(context.state.showColonizeModal).toBe(true);
    await waitFor(() => expect(screen.getByRole("heading", { name: "Colony ship arrived at Beta" })).toBeTruthy());
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
  });

  it("chains colony-base, arrival, and artificial-planet modals without overlap", async () => {
    const initial = game({ fleets: [fleet(11, 1, { turnsRemaining: 1, destinationStarId: 2 })] });
    const { context, advance } = await setup(initial);
    await advance(game({
      turn: 2,
      fleets: [fleet(11, 2)],
      events: [arrival(11, 2)],
      pendingColonyBases: { 1: [101] },
      pendingArtificialPlanets: { 1: [101] },
    }));

    expect(context.state.showColonizeModal).toBe(true);
    await waitFor(() => expect(screen.getByText("Colony Base Ready")).toBeTruthy());
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    context.closeColonizeModal();
    expect(context.state.showColonizeModal).toBe(true);
    expect(context.state.showArtificialPlanetModal).toBe(false);
    await waitFor(() => expect(screen.getByRole("heading", { name: "Colony ship arrived at Beta" })).toBeTruthy());
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    context.closeColonizeModal();
    expect(context.state.showColonizeModal).toBe(false);
    expect(context.state.showArtificialPlanetModal).toBe(true);
    await waitFor(() => expect(screen.getByRole("heading", { name: "Select Artificial Planet Target" })).toBeTruthy());
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
  });
});

function submittedTurnBodies() {
  return vi.mocked(fetch).mock.calls
    .filter(([input, init]) => String(input).endsWith("/turn") && init?.method === "POST")
    .map(([, init]) => JSON.parse(String(init?.body)));
}

describe("completed construction prompts after Close or reload", () => {
  const colonyBaseGame = (pending: Record<number, number[]> = { 1: [101] }) => game({
    stars: [star(1, "Alpha", [{ environment: 0, owner: 1 }, 0, 3]), star(2, "Beta")],
    pendingColonyBases: pending,
  });

  it("restores Colony Base prompt state from a loaded game and keeps a reopen control after Close", async () => {
    const { context } = await setup(colonyBaseGame());

    // Loading never auto-opens, but the prompt state and the control are restored.
    expect(context.state.showColonizeModal).toBe(false);
    expect(context.state.pendingColonyBasePlanets).toEqual([101]);
    expect(context.readyColonyBasePlanets()).toEqual([101]);
    const reopen = await screen.findByRole("button", { name: "Colony Base ready – choose a planet" });

    fireEvent.click(reopen);
    expect(context.state.showColonizeModal).toBe(true);
    await waitFor(() => expect(screen.getByText("Colony Base Ready")).toBeTruthy());
    expect(document.querySelectorAll(".colonize-planet-card.is-eligible")).toHaveLength(2);

    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(context.state.showColonizeModal).toBe(false);
    expect(screen.queryByRole("dialog")).toBeNull();

    // Still available for the rest of the turn.
    fireEvent.click(screen.getByRole("button", { name: "Colony Base ready – choose a planet" }));
    await waitFor(() => expect(screen.getByText("Colony Base Ready")).toBeTruthy());
    fireEvent.click(screen.getByText("Alpha 3").closest("button")!);
    expect(context.state.pendingCommands.colonize).toEqual([{ planet_id: 103 }]);
    expect(context.state.showColonizeModal).toBe(false);
    expect(screen.queryByRole("button", { name: "Colony Base ready – choose a planet" })).toBeNull();

    await context.endTurn();
    expect(submittedTurnBodies().at(-1)?.commands?.colonize).toEqual({ planet_id: 103 });
  });

  it("rebuilds the Colony Base prompt on refresh after the turn-advance popup was closed", async () => {
    const { context, games, advance } = await setup(game({ stars: colonyBaseGame().galaxy.stars }));
    expect(screen.queryByRole("button", { name: "Colony Base ready – choose a planet" })).toBeNull();

    await advance(colonyBaseGame());
    expect(context.state.showColonizeModal).toBe(true);
    context.closeColonizeModal();
    expect(context.state.pendingColonyBasePlanets).toEqual([]);
    expect(await screen.findByRole("button", { name: "Colony Base ready – choose a planet" })).toBeTruthy();

    games.set("g", colonyBaseGame());
    await context.refreshGame();
    expect(context.state.showColonizeModal).toBe(false);
    expect(context.state.pendingColonyBasePlanets).toEqual([101]);

    context.openColonyBasePrompt();
    expect(context.state.showColonizeModal).toBe(true);
    expect(context.state.pendingColonyBasePlanets).toEqual([101]);
    expect(context.state.pendingColonyShipFleets).toEqual([]);
  });

  it("restores Artificial Planet prompt state from a loaded game and keeps a reopen control after Close", async () => {
    const { context } = await setup(game({
      stars: [star(1, "Alpha", [{ environment: 0, owner: 1 }, 1]), star(2, "Beta")],
      pendingArtificialPlanets: { 1: [101] },
    }));

    expect(context.state.showArtificialPlanetModal).toBe(false);
    expect(context.state.pendingArtificialPlanetSourcePlanets).toEqual([101]);
    fireEvent.click(await screen.findByRole("button", { name: "Artificial Planet ready – choose a target" }));
    expect(context.state.showArtificialPlanetModal).toBe(true);
    await waitFor(() => expect(screen.getByRole("heading", { name: "Select Artificial Planet Target" })).toBeTruthy());

    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(context.state.showArtificialPlanetModal).toBe(false);

    fireEvent.click(screen.getByRole("button", { name: "Artificial Planet ready – choose a target" }));
    await waitFor(() => expect(screen.getByText("Alpha 2")).toBeTruthy());
    fireEvent.click(screen.getByText("Alpha 2").closest("button")!);
    expect(context.state.pendingCommands.artificialPlanet).toEqual([{ source_planet_id: 101, target_planet_id: 102 }]);
    expect(screen.queryByRole("button", { name: "Artificial Planet ready – choose a target" })).toBeNull();

    await context.endTurn();
    expect(submittedTurnBodies().at(-1)?.commands?.artificial_planet).toEqual({ source_planet_id: 101, target_planet_id: 102 });
  });

  it("hides both reopen controls while waiting, including after refresh, and restores them on game_update", async () => {
    const baseButton = "Colony Base ready – choose a planet";
    const artificialButton = "Artificial Planet ready – choose a target";
    const initial = {
      ...game({
        stars: [star(1, "Alpha", [{ environment: 0, owner: 1 }, 0, 3, 1]), star(2, "Beta")],
        pendingColonyBases: { 1: [101] },
        pendingArtificialPlanets: { 1: [101] },
      }),
      turn_status: {
        mode: "simultaneous" as const,
        ready_player_ids: [],
        waiting_player_ids: [1, 2],
        required_player_ids: [1, 2],
      },
    };
    const waiting = {
      ...initial,
      turn_status: { ...initial.turn_status, ready_player_ids: [1], waiting_player_ids: [2] },
    };
    const { context, games } = await setup(initial, {
      ok: true,
      advanced: false,
      turn_status: waiting.turn_status,
    });

    fireEvent.click(await screen.findByRole("button", { name: baseButton }));
    fireEvent.click(screen.getByText("Alpha 2").closest("button")!);
    fireEvent.click(await screen.findByRole("button", { name: artificialButton }));
    fireEvent.click(screen.getByText("Alpha 4").closest("button")!);
    games.set("g", waiting);
    await context.endTurn();
    const waitingButton = await screen.findByRole<HTMLButtonElement>("button", { name: "Waiting" });
    expect(waitingButton.disabled).toBe(true);
    expect(screen.queryByRole("button", { name: baseButton })).toBeNull();
    expect(screen.queryByRole("button", { name: artificialButton })).toBeNull();

    await context.refreshGame();
    expect(screen.queryByRole("button", { name: baseButton })).toBeNull();
    expect(screen.queryByRole("button", { name: artificialButton })).toBeNull();

    FakeWebSocket.latest.onmessage?.(new MessageEvent("message", {
      data: JSON.stringify({ game_update: { ...initial, current_turn: 2 } }),
    }));
    expect(await screen.findByRole("button", { name: baseButton })).toBeTruthy();
    expect(screen.getByRole("button", { name: artificialButton })).toBeTruthy();
    expect(screen.getByRole<HTMLButtonElement>("button", { name: "End Turn" }).disabled).toBe(false);
  });

  it("submits a base order even with an idle colony ship in the same system", async () => {
    const { context } = await setup({ ...colonyBaseGame(), fleets: [fleet(11, 1)] });
    fireEvent.click(await screen.findByRole("button", { name: "Colony Base ready – choose a planet" }));
    fireEvent.click(screen.getByText("Alpha 2").closest("button")!);

    await context.endTurn();
    expect(submittedTurnBodies().at(-1)?.commands?.colonize).toEqual({ planet_id: 102 });
  });

  it("only offers unqueued targets when reopening for a second base in the same system", async () => {
    const buttonName = "Colony Base ready – choose a planet";
    const { context } = await setup(colonyBaseGame({ 1: [101, 101] }));
    fireEvent.click(await screen.findByRole("button", { name: buttonName }));
    fireEvent.click(screen.getByText("Alpha 2").closest("button")!);

    fireEvent.click(screen.getByRole("button", { name: buttonName }));
    expect(screen.queryByText("Alpha 2")).toBeNull();
    fireEvent.click(screen.getByText("Alpha 3").closest("button")!);
    expect(screen.queryByRole("button", { name: buttonName })).toBeNull();

    await context.endTurn();
    expect(submittedTurnBodies().at(-1)?.commands?.colonize_many).toEqual([
      { planet_id: 102 },
      { planet_id: 103 },
    ]);
  });

  it("shows no control for bases on lost planets or systems without targets", async () => {
    const { context } = await setup(game({
      stars: [star(1, "Alpha", [{ environment: 0, owner: 2 }, 0]), star(2, "Beta", [{ environment: 0, owner: 1 }, 1])],
      pendingColonyBases: { 1: [101, 201] },
    }));
    expect(context.state.pendingColonyBasePlanets).toEqual([]);
    expect(screen.queryByRole("button", { name: "Colony Base ready – choose a planet" })).toBeNull();
  });
});
