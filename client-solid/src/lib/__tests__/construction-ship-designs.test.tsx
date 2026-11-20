import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import { createStore } from "solid-js/store";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ConstructionPanel } from "../../components/ConstructionPanel";
import {
  listConstructionShipDesigns,
  shipDesignDisabledReason,
} from "../construction";
import type {
  GameViewModel,
  PlanetViewModel,
  PlayerAvailabilityViewModel,
  ShipDesignViewModel,
} from "../types/domain";
import type { useAppContext } from "../../state/app-context";

const mocked = vi.hoisted(() => ({
  context: null as unknown as ReturnType<typeof useAppContext>,
}));
vi.mock("../../state/app-context", () => ({
  useAppContext: () => mocked.context,
}));
afterEach(cleanup);

type DesignParts = {
  hull?: string;
  drive?: string;
  beams?: string[];
  missiles?: string[];
};

function design(name: string, parts: DesignParts = {}): ShipDesignViewModel {
  return {
    name,
    beam: parts.beams?.[0] ?? "",
    missile: parts.missiles?.[0] ?? "",
    beams: parts.beams ?? [],
    missiles: parts.missiles ?? [],
    drive: { name: parts.drive ?? "Nuclear" },
    computer: { name: "None" },
    shield: { name: "None" },
    armor: { name: "Titanium" },
    hullSize: { name: parts.hull ?? "Frigate" },
    fuelCell: { name: "Standard" },
    baseSpace: 0,
    isCommon: false,
  } as unknown as ShipDesignViewModel;
}

const AVAILABLE: PlayerAvailabilityViewModel = {
  buildings: [],
  hullSizes: ["Frigate", "Destroyer"],
  drives: ["Nuclear"],
  armors: ["Titanium"],
  computers: ["None"],
  fuelCells: ["Standard"],
  shields: ["None"],
  beams: ["Laser"],
  missiles: [],
  shipSystems: [],
};

const BUILT_IN = design("Flunker I");
const CUSTOM_FRIGATE = design("Raider", { beams: ["Laser"] });
const SECOND_CUSTOM_FRIGATE = design("Picket", { beams: ["Laser"] });
const UNRESEARCHED_DRIVE = design("Racer", { drive: "Fusion" });
const UNRESEARCHED_MISSILE = design("Striker", { missiles: ["Nuclear Missile"] });
const DESTROYER = design("Brick", { hull: "Destroyer" });

describe("listConstructionShipDesigns", () => {
  it("lists multiple designs per hull with built-ins before custom designs", () => {
    const entries = listConstructionShipDesigns(
      [BUILT_IN],
      [CUSTOM_FRIGATE, SECOND_CUSTOM_FRIGATE],
      AVAILABLE,
    );
    expect(entries.map((entry) => entry.design.name)).toEqual([
      "Flunker I",
      "Raider",
      "Picket",
    ]);
    expect(entries.every((entry) => entry.disabledReason === null)).toBe(true);
  });

  it("has no slot cap and groups designs by hull, Frigates first", () => {
    const many = Array.from({ length: 8 }, (_, i) => design(`Custom ${i}`));
    const entries = listConstructionShipDesigns([DESTROYER, BUILT_IN], many, AVAILABLE);
    expect(entries).toHaveLength(10);
    expect(entries.map((entry) => entry.design.hullSize.name)).toEqual([
      ...Array(9).fill("Frigate"),
      "Destroyer",
    ]);
  });

  it("keeps designs with unresearched parts, disabled with the reason", () => {
    const entries = listConstructionShipDesigns(
      [BUILT_IN],
      [UNRESEARCHED_DRIVE, UNRESEARCHED_MISSILE],
      AVAILABLE,
    );
    expect(entries.map((entry) => [entry.design.name, entry.disabledReason])).toEqual([
      ["Flunker I", null],
      ["Racer", "Drive Fusion not researched"],
      ["Striker", "Missile Nuclear Missile not researched"],
    ]);
  });

  it("drops exact duplicate names, keeping the first", () => {
    const entries = listConstructionShipDesigns([BUILT_IN], [design("Flunker I")], AVAILABLE);
    expect(entries.map((entry) => entry.design.name)).toEqual(["Flunker I"]);
  });
});

describe("shipDesignDisabledReason", () => {
  it("explains unresearched beams, hulls and unbuildable hulls", () => {
    expect(shipDesignDisabledReason(design("A", { beams: ["Mass Driver"] }), AVAILABLE)).toBe(
      "Beam Mass Driver not researched",
    );
    expect(shipDesignDisabledReason(design("B", { hull: "Cruiser" }), AVAILABLE)).toBe(
      "Hull Cruiser not researched",
    );
    expect(shipDesignDisabledReason(DESTROYER, AVAILABLE)).toBe(
      "Only Frigate hulls can be built",
    );
    expect(shipDesignDisabledReason(CUSTOM_FRIGATE, AVAILABLE)).toBeNull();
  });

  it("treats a missing availability block (old saves) as nothing researched", () => {
    expect(shipDesignDisabledReason(BUILT_IN, undefined)).toBe("Hull Frigate not researched");
  });
});

function renderPanel(playerDesigns: ShipDesignViewModel[]) {
  const planet = {
    id: 7,
    name: "Home",
    owner: 1,
    parentStar: 3,
    environment: 11,
    gravity: 2,
    size: 3,
    population: 5,
    buildings: [],
    buildQueue: [],
    currentProject: null,
    autobuild: false,
    industryStack: 0,
    buildBucket: 0,
    isBuilding: false,
    food: { farmers: 1, produced_per_farmer: 2, produced_per_building: 0 },
    industry: { workers: 2, produced_per_worker: 2, produced_per_building: 0, produced_per_colonist: 0 },
    science: { scientists: 1, produced_per_scientist: 2, produced_per_building: 0 },
    morale: { bonus: 0, multiplier: 1, sources: [] },
    income: { taxes: 0, buildings: 0, industryTax: 0, tradeGoods: 0, maintenance: 0, total: 0, bonus: 0 },
    pollution: 0,
    gravityMultiplier: 1,
    maxPopulation: 10,
  } as unknown as PlanetViewModel;
  const game = {
    id: "picker",
    currentTurn: 3501,
    galaxy: { width: 10, height: 10, stars: [{ id: 3, name: "Sol", x: 0, y: 0, planets: [planet] }] },
    players: [
      {
        id: 1,
        name: "Ada",
        color: "#fff",
        available: AVAILABLE,
        availableBuildings: [],
        researchedTechs: [],
        shipDesigns: playerDesigns,
        contacts: [],
      },
    ],
    fleets: [],
    resources: {
      buildingCollection: { buildings: [] },
      shipDesignCollection: { shipDesigns: [BUILT_IN] },
      techCollection: { techs: [] },
    },
  } as unknown as GameViewModel;
  const [state, setState] = createStore({
    game,
    isBusy: false,
    pendingCommands: {
      build: [] as { planetId: number; building: string; build_queue: string[] }[],
      buyProduction: [],
    },
  });
  const changeBuildQueue = vi.fn((planetId: number, names: string[]) => {
    setState("pendingCommands", "build", [
      { planetId, building: names[0] ?? "", build_queue: names.slice(1) },
    ]);
  });
  mocked.context = {
    state,
    currentPlayer: () => state.game.players[0],
    changeBuildQueue,
    setPlanetAutobuild: vi.fn(),
    buyProduction: vi.fn(),
    cancelBuyProduction: vi.fn(),
  } as unknown as ReturnType<typeof useAppContext>;
  render(() => <ConstructionPanel planet={planet} />);
  const openPicker = () => fireEvent.click(document.querySelector(".construction-widget")!);
  openPicker();
  const slot = (name: string) =>
    [...document.querySelectorAll<HTMLButtonElement>(".construction-design-slot")].find(
      (button) => button.firstElementChild?.textContent === name,
    );
  return { slot, changeBuildQueue, openPicker };
}

describe("ConstructionPanel ship design picker", () => {
  it("shows a custom Frigate alongside the built-in Frigate and queues it", () => {
    const { slot, changeBuildQueue } = renderPanel([CUSTOM_FRIGATE]);
    expect(slot("Flunker I")?.disabled).toBe(false);
    const custom = slot("Raider");
    expect(custom).toBeDefined();
    expect(custom!.disabled).toBe(false);
    fireEvent.click(custom!);
    expect(changeBuildQueue).toHaveBeenLastCalledWith(7, expect.arrayContaining(["Raider"]));
  });

  it("lists and queues same-hull designs whose names differ only by case", () => {
    const { slot, changeBuildQueue, openPicker } = renderPanel([CUSTOM_FRIGATE, design("raider")]);
    expect(slot("Raider")?.disabled).toBe(false);
    expect(slot("raider")?.disabled).toBe(false);

    fireEvent.click(slot("raider")!);
    expect(changeBuildQueue).toHaveBeenLastCalledWith(7, ["raider"]);
    fireEvent.click(slot("Raider")!);
    expect(changeBuildQueue).toHaveBeenLastCalledWith(7, ["raider", "Raider"]);

    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    openPicker();
    fireEvent.click(slot("Flunker I")!);
    expect(changeBuildQueue).toHaveBeenLastCalledWith(7, ["raider", "Raider", "Flunker I"]);
  });

  it("selects the intended design when two names have the same weighted hash", () => {
    const { slot, changeBuildQueue } = renderPanel([design("Db Scout"), design("Bc Scout")]);
    fireEvent.click(slot("Bc Scout")!);
    expect(screen.getByRole("heading", { name: "Bc Scout" })).toBeTruthy();
    expect(changeBuildQueue).toHaveBeenLastCalledWith(7, ["Bc Scout"]);
  });

  it("shows a design with unresearched parts disabled with the reason", () => {
    const { slot, changeBuildQueue } = renderPanel([UNRESEARCHED_DRIVE]);
    const racer = slot("Racer");
    expect(racer).toBeDefined();
    expect(racer!.disabled).toBe(true);
    expect(racer!.title).toBe("Drive Fusion not researched");
    expect(screen.getByText("Drive Fusion not researched")).toBeTruthy();
    fireEvent.click(racer!);
    expect(changeBuildQueue).not.toHaveBeenCalled();
  });
});
