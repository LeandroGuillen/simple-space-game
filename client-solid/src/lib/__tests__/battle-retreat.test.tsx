import { cleanup, fireEvent, render, waitFor } from "@solidjs/testing-library";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { BattlePage } from "../../routes/BattlePage";
import { currentBattleShip, nearestEnemyShip } from "../types/battle";
import type { ApiTacticalBattle, ApiTacticalShip } from "../types/battle";

const { getBattle, sendBattleAction, sceneConfig } = vi.hoisted(() => ({
  getBattle: vi.fn(),
  sendBattleAction: vi.fn(),
  sceneConfig: {} as { onInspectShip?: (ship: ApiTacticalShip | null) => void },
}));

vi.mock("@solidjs/router", () => ({
  useNavigate: () => vi.fn(),
  useParams: () => ({ battleId: "7" }),
}));
vi.mock("../../state/app-context", () => ({
  useAppContext: () => ({
    state: { session: { playerId: 1, selectedGameId: "test" } },
    getBattle,
    sendBattleAction,
  }),
}));
vi.mock("../../components/battle/BattleScene", () => ({ BattleScene: class {} }));
vi.mock("phaser", () => ({
  default: {
    Scale: { RESIZE: 1 },
    Game: class {
      scene = {
        add: (_id: string, _scene: unknown, _start: boolean, config: {
          battle: ApiTacticalBattle;
          onSettled: (battle: ApiTacticalBattle) => void;
          onInspectShip: (ship: ApiTacticalShip | null) => void;
        }) => {
          sceneConfig.onInspectShip = config.onInspectShip;
          config.onSettled(config.battle);
        },
        getScene: () => ({ applyBattle: vi.fn() }),
      };
      destroy() {}
    },
  },
}));

const ship = (id: number, owner_id: number, x: number) => ({
  id, owner_id, name: `Ship ${id}`, x, y: 0, destroyed: false,
  status: { current_structure_hp: 5, max_structure_hp: 5 },
}) as ApiTacticalShip;

const battle = (ships: ApiTacticalShip[]): ApiTacticalBattle => ({
  id: 7, game_turn: 1, star_id: 4, status: "active", grid_width: 14, grid_height: 10,
  round: 1, turn_order: [1], turn_index: 0, human_owner_ids: [1, 2], ships, events: [],
});

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(640);
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(480);
  vi.stubGlobal("ResizeObserver", class {
    observe() {}
    disconnect() {}
  });
  sendBattleAction.mockReset();
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("offers Retreat for the acting ship when the server provides a destination", async () => {
  const acting = { ...ship(1, 1, 0), retreat_destination_star_id: 9 };
  const loaded = battle([acting]);
  getBattle.mockResolvedValue(loaded);
  sendBattleAction.mockResolvedValue(loaded);
  const view = render(() => <BattlePage />);
  const button = view.getByRole<HTMLButtonElement>("button", { name: "Retreat" });
  await waitFor(() => expect(button.disabled).toBe(false));
  fireEvent.click(button);
  expect(sendBattleAction).toHaveBeenCalledExactlyOnceWith(7, { type: "retreat", ship_id: 1 });
});

it("explains a missing destination and leaves the other orders usable", async () => {
  getBattle.mockResolvedValue(battle([ship(1, 1, 0)]));
  const view = render(() => <BattlePage />);
  const retreat = view.getByRole<HTMLButtonElement>("button", { name: "Retreat" });
  const done = view.getByRole<HTMLButtonElement>("button", { name: "Done" });
  await waitFor(() => expect(done.disabled).toBe(false));
  expect(retreat.disabled).toBe(true);
  expect(retreat.closest("[title]")?.getAttribute("title")).toMatch(/no other owned colony or previous star/i);
  fireEvent.click(retreat);
  expect(sendBattleAction).not.toHaveBeenCalled();
});

it("keeps queued ships targetable and excludes ships that already retreated", () => {
  const acting = ship(1, 1, 0);
  const departed = { ...ship(2, 2, 1), retreated: true };
  const waiting = { ...ship(3, 2, 2), retreating: true };
  const current = battle([acting, departed, waiting]);
  expect(nearestEnemyShip(current, acting)).toBe(waiting);
  expect(currentBattleShip({ ...current, turn_order: [2] })).toBeNull();
});

it("shows Retreating on every queued ship the HUD displays, not just the acting ship", async () => {
  const acting = ship(1, 1, 0);
  const ownQueued = { ...ship(2, 1, 1), retreating: true };
  const enemyQueued = { ...ship(3, 2, 2), retreating: true };
  getBattle.mockResolvedValue({ ...battle([acting, ownQueued, enemyQueued]), turn_order: [1, 2, 3] });
  const view = render(() => <BattlePage />);
  const shipPanel = () => view.getByRole("region", { name: "Ship" });
  await waitFor(() => expect(shipPanel().textContent).toContain("Ship 1"));
  expect(shipPanel().textContent).not.toContain("Retreating");
  for (const queued of [ownQueued, enemyQueued]) {
    sceneConfig.onInspectShip!(queued);
    await waitFor(() => expect(shipPanel().textContent).toContain(queued.name));
    expect(shipPanel().textContent).toContain("· Retreating");
  }
  sceneConfig.onInspectShip!(null);
  await waitFor(() => expect(shipPanel().textContent).toContain("Ship 1"));
  expect(shipPanel().textContent).not.toContain("Retreating");
});
