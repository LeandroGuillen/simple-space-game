import { cleanup, render, waitFor } from "@solidjs/testing-library";
import { afterEach, describe, expect, it, vi } from "vitest";
import { battleCombatSpeed, raceCombatSpeedBonus } from "../combat-speed";
import { mapGame } from "../mappers";
import { ShipEditorPage } from "../../routes/ShipEditorPage";

const appState = vi.hoisted(() => ({
  state: {
    session: { serverUrl: "http://example.test", playerId: 1 },
    game: null as unknown,
  },
}));

vi.mock("@solidjs/router", () => ({ useNavigate: () => vi.fn() }));
vi.mock("../../state/app-context", () => ({ useAppContext: () => appState }));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.sessionStorage.clear();
  appState.state.game = null;
});

describe("battleCombatSpeed", () => {
  it("matches the tactical battle: drive speed floored at 1, plus race bonus", () => {
    // Catalog drives: Nuclear 0, Fusion 1, Ion 2, Interphased 5.
    expect([0, 1, 2, 5].map((s) => battleCombatSpeed(s))).toEqual([1, 1, 2, 5]);
    expect([0, 1, 2, 5].map((s) => battleCombatSpeed(s, 2))).toEqual([3, 3, 4, 7]);
  });

  it("reads the race bonus from the player's race stats", () => {
    expect(raceCombatSpeedBonus({ race: { stats: { combat_speed_bonus: 2 } } } as never)).toBe(2);
    expect(raceCombatSpeedBonus({} as never)).toBe(0);
    expect(raceCombatSpeedBonus(null)).toBe(0);
  });
});

const parts = {
  drives: [
    { name: "Nuclear", interstellar_speed: 1, combat_speed: 0 },
    { name: "Ion", interstellar_speed: 3, combat_speed: 2 },
  ],
  armors: [{ name: "Titanium", multiplier: 1, ground_troop_strength: 1 }],
  computers: [{ name: "None", beam_attack_bonus: 0 }],
  shields: [{ name: "None", recharge_rate: 0, reduce_damage: 0, absortion_factor: 0 }],
  hull_sizes: [{ name: "Frigate", space: 10 }],
  fuel_cells: [{ name: "Standard", autonomy: 4 }],
  beams: [{ name: "Laser", minDamage: 1, maxDamage: 4 }],
  missiles: [],
};

async function renderEditor(combatSpeedBonus?: number) {
  appState.state.game = {
    players: [{ id: 1, raceCombatSpeedBonus: combatSpeedBonus, available: { armors: ["Titanium"] } }],
  };
  vi.stubGlobal("fetch", vi.fn(async (url: string) =>
    new Response(JSON.stringify(url.endsWith("/shipparts") ? parts : { ship_designs: [] }))));
  const view = render(() => <ShipEditorPage />);
  await waitFor(() => expect(view.container.textContent).toContain("Combat speed"));
  return view;
}

function shownCombatSpeed(container: HTMLElement): string | undefined {
  const label = Array.from(container.querySelectorAll("*")).find(
    (el) => el.children.length === 0 && el.textContent === "Combat speed",
  );
  return label?.nextElementSibling?.textContent ?? undefined;
}

describe("Ship Editor combat speed", () => {
  it("shows the battle value for a Nuclear drive, not the raw catalog 0", async () => {
    const view = await renderEditor();
    expect(shownCombatSpeed(view.container)).toBe("1");
  });

  it("includes the Trans-Dimensional +2 bonus like the battle HUD", async () => {
    const view = await renderEditor(2);
    expect(shownCombatSpeed(view.container)).toBe("3");
  });
});

describe("player mapping", () => {
  it("carries the race combat speed bonus into the view model", () => {
    const game = mapGame({
      players: [{ id: 1, name: "A", color: "#fff", race: { name: "Phase", stats: { combat_speed_bonus: 2 } } }],
      galaxy: { stars: [] },
      fleets: [],
      resources: { ship_parts: parts, building_collection: { buildings: [] }, ship_design_collection: { ship_designs: [] } },
    } as never);
    expect(game.players[0].raceCombatSpeedBonus).toBe(2);
  });
});
