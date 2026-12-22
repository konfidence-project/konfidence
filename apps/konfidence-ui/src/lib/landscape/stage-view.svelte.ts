import { createTabs } from "@konfidence/design-system/components";
import type { TabItem, TabsState } from "@konfidence/design-system/components";
import type { Stage, StageVersion } from "#lib/konfidence-api/types.ts";

type StageRole = "target" | "active";
type StageTab = "overview" | "vector" | "artifacts";

const STAGE_TABS: readonly TabItem<StageTab>[] = [
  { label: "Overview", value: "overview" },
  { label: "Vector", value: "vector" },
  { label: "Artifacts", value: "artifacts" },
];

const stageVersion = (stage: Stage, role: StageRole): StageVersion | undefined =>
  role === "target" ? stage.targetStageVersion : stage.activeStageVersion;

/** Identity of a stage's details; selections of another identity are discarded. */
const stageViewKey = (projectId: string, stage: Pick<Stage, "id" | "landscapeId">): string =>
  JSON.stringify([projectId, stage.landscapeId, stage.id]);

interface StageSelection {
  /** The {@link stageViewKey} the selection belongs to. */
  key: string | undefined;
  role?: StageRole;
  tab: StageTab;
}

/**
 * Selected version role and tab of the stage details shown by one component, plus the state
 * of their tab bar. Create it while the owning component initialises.
 */
class StageView {
  readonly #key: () => string | undefined;
  readonly #stage: () => Stage | undefined;
  /** A string, so refreshed stage data with the same identity keeps the selection. */
  readonly #stageKey = $derived.by(() => this.#key());
  // Overridden by each selection and recomputed, so reset, when the stage key changes,
  // including when the same stage opens again.
  #selection = $derived.by((): StageSelection => ({
    key: this.#stageKey,
    tab: "overview",
  }));
  readonly tabs: TabsState<StageTab>;

  /** `key` is the {@link stageViewKey} of the shown stage, undefined while none is shown. */
  constructor(key: () => string | undefined, stage: () => Stage | undefined) {
    this.#key = key;
    this.#stage = stage;
    this.tabs = createTabs(() => ({
      id: "stage-details-tabs",
      onValueChange: (tab) => (this.tab = tab),
      value: this.tab,
    }));
  }

  get tab(): StageTab {
    return this.#selection.tab;
  }

  set tab(tab: StageTab) {
    this.#selection = { ...this.#selection, tab };
  }

  /** The selected role, defaulting to target, or active when there is no target. */
  get role(): StageRole | undefined {
    const stage = this.#stage();
    if (!stage) {
      return undefined;
    }
    const selected = this.#selection.role;
    if (selected && stageVersion(stage, selected)) {
      return selected;
    }
    if (stage.targetStageVersion) {
      return "target";
    }
    return stage.activeStageVersion ? "active" : undefined;
  }

  set role(role: StageRole) {
    this.#selection = { ...this.#selection, role };
  }

  get version(): StageVersion | undefined {
    const stage = this.#stage();
    const { role } = this;
    return stage && role && stageVersion(stage, role);
  }
}

export { STAGE_TABS, StageView, stageVersion, stageViewKey };
export type { StageRole, StageTab };
