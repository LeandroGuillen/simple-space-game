import { cleanup, render, waitFor } from "@solidjs/testing-library";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { BattlePage } from "../../routes/BattlePage";
import type { ApiTacticalBattle, ApiTacticalShip } from "../types/battle";

const { getBattle } = vi.hoisted(() => ({ getBattle: vi.fn() }));

vi.mock("@solidjs/router", () => ({
  useNavigate: () => vi.fn(),
  useParams: () => ({ battleId: "7" }),
}));
vi.mock("../../state/app-context", () => ({
  useAppContext: () => ({
    state: { session: { playerId: 1, selectedGameId: "test" } },
    getBattle,
    sendBattleAction: vi.fn(),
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
        }) => config.onSettled(config.battle),
        getScene: () => ({ applyBattle: vi.fn() }),
      };
      destroy() {}
    },
  },
}));

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(640);
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(480);
  vi.stubGlobal("ResizeObserver", class {
    observe() {}
    disconnect() {}
  });
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("labels the ship's combat speed 'Combat speed', matching the Ship Editor", async () => {
  const ship = {
    id: 1, owner_id: 1, name: "Ship 1", x: 0, y: 0, destroyed: false,
    combat_speed: 3, moves_left: 2,
    status: { current_structure_hp: 5, max_structure_hp: 5 },
  } as ApiTacticalShip;
  getBattle.mockResolvedValue({
    id: 7, game_turn: 1, star_id: 4, status: "active", grid_width: 14, grid_height: 10,
    round: 1, turn_order: [1], turn_index: 0, human_owner_ids: [1], ships: [ship], events: [],
  } satisfies ApiTacticalBattle);
  const view = render(() => <BattlePage />);
  const panel = () => view.getByRole("region", { name: "Systems" });
  await waitFor(() => expect(panel().querySelector("dl")).not.toBeNull());

  const label = Array.from(panel().querySelectorAll("dt")).find((dt) => dt.textContent === "Combat speed");
  expect(label?.nextElementSibling?.textContent).toBe("3");
  expect(panel().textContent).not.toContain("Max Speed");
});
