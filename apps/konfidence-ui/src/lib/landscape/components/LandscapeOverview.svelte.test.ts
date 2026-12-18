import "../../../app.css";
import { page } from "vitest/browser";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render } from "vitest-browser-svelte";
import type { Landscape, Stage, VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
import LandscapeOverview from "./LandscapeOverviewTestContainer.svelte";

const navigation = vi.hoisted(() => ({
  goto: vi.fn<(url: URL | string, options?: Record<string, unknown>) => Promise<void>>(),
  pushState: vi.fn<(url: string | URL, state: App.PageState) => void>(),
  replaceState: vi.fn<(url: string | URL, state: App.PageState) => void>(),
}));
const appState = vi.hoisted(() => ({
  page: {
    state: {} as App.PageState,
    url: new URL("http://127.0.0.1/projects/payments/landscape"),
  },
}));

const api = vi.hoisted(() => ({ GET: vi.fn() }));
vi.mock("#lib/konfidence-api/client-instance.ts", () => ({ getApiClient: () => api }));

vi.mock("$app/navigation", () => ({
  goto: navigation.goto,
  pushState: navigation.pushState,
  replaceState: navigation.replaceState,
}));
vi.mock("$app/state", () => appState);

const setUrl = (search: string): void => {
  appState.page.url = new URL(`http://127.0.0.1/projects/payments/landscape${search}`);
};

const setStageOverlay = (landscapeId: string, stageId: string): void => {
  appState.page.state = {
    overlayOrigin: "landscape",
    stageOverlay: { landscapeId, projectId: "payments", stageId },
  };
};

const landscapes: readonly Landscape[] = [{ id: "primary", name: "Primary" }];
const stage: Stage = {
  activeStageVersion: {
    id: "dev-api-v1",
    stageGeneration: 1,
    status: "Ready",
    vector: "registry.example.com/delivery/vector:1.0.0",
    vectorDeploymentId: "dev-api-v1",
  },
  id: "dev-api",
  landscapeId: "primary",
  name: "dev-api",
  targetStageVersion: {
    id: "dev-api-v2",
    stageGeneration: 2,
    status: "DeployingVector",
    vector: "registry.example.com/delivery/vector:2.0.0",
    vectorDeploymentId: "dev-api-v2",
  },
};
const stages: readonly Stage[] = [stage];
const promotionConfigs: readonly VectorPromotionConfig[] = [];

const rolledOutStage: Stage = {
  activeStageVersion: {
    id: "dev-api-v1",
    stageGeneration: 1,
    status: "Ready",
    vector: "registry.example.com/delivery/vector:1.0.0",
    vectorDeploymentId: "dev-api-v1",
  },
  id: "prod-api",
  landscapeId: "primary",
  name: "prod-api",
  targetStageVersion: {
    id: "dev-api-v1",
    stageGeneration: 1,
    status: "Ready",
    vector: "registry.example.com/delivery/vector:1.0.0",
    vectorDeploymentId: "dev-api-v1",
  },
};

const baseProps = {
  embedded: false,
  landscapes,
  onRetry: vi.fn(),
  projectId: "payments",
  promotionConfigs,
  stages,
  status: "ready" as const,
};

const markerShape = (path: SVGPathElement): SVGPolylineElement => {
  const markerId = path.getAttribute("marker-end")!.match(/^url\(['"]?#(?<id>.+?)['"]?\)$/)!
    .groups!.id!;
  return document.getElementById(markerId)!.querySelector<SVGPolylineElement>("polyline")!;
};

beforeEach(() => {
  api.GET.mockImplementation(async (path: string) => ({
    data: path.includes("/vectors/diff")
      ? {
          components: [],
          left: rolledOutStage.targetStageVersion!.vector,
          right: stage.targetStageVersion!.vector,
        }
      : rolledOutStage,
    response: { ok: true, status: 200 },
  }));
  navigation.goto.mockReset();
  navigation.goto.mockResolvedValue();
  navigation.pushState.mockReset();
  navigation.replaceState.mockReset();
  appState.page.state = {};
  setUrl("");
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("<LandscapeOverview> stage overlay", () => {
  it("pre-opens the overlay from shallow route state", async () => {
    setStageOverlay("primary", "dev-api");
    await render(LandscapeOverview, baseProps);

    await expect.element(page.getByRole("dialog", { name: "dev-api" })).toBeVisible();
    await expect
      .element(page.getByRole("link", { name: "Open in Promotions" }))
      .not.toBeInTheDocument();
  });

  it("keeps the overlay closed with no shallow route state", async () => {
    await render(LandscapeOverview, baseProps);

    await expect.element(page.getByRole("dialog")).not.toBeInTheDocument();
  });

  it("renders stage details for the shallow route state", async () => {
    setStageOverlay("primary", "dev-api");
    await render(LandscapeOverview, baseProps);

    const dialog = page.getByRole("dialog", { name: "dev-api" });
    await expect.element(dialog).toBeVisible();
    await expect.element(dialog.getByRole("group", { name: "Select stage version" })).toBeVisible();
    const target = dialog.getByRole("region", { name: "Target version" });
    await expect.element(target.getByText("dev-api-v2", { exact: true })).toBeVisible();
    await expect.element(target.getByText("Deploying vector", { exact: true })).toBeVisible();
  });

  it("highlights the selected stage's card when its overlay is open", async () => {
    setStageOverlay("primary", "dev-api");
    await render(LandscapeOverview, baseProps);

    const selectedCard = page
      .getByRole("link", { name: "View details for stage dev-api in Primary" })
      .element() as HTMLElement;
    await vi.waitFor(() => {
      expect(selectedCard.classList.contains("stage-card--selected")).toBe(true);
    });
  });

  it("does not open the overlay for an unknown stage reference", async () => {
    setStageOverlay("primary", "missing");
    await render(LandscapeOverview, baseProps);

    await expect.element(page.getByRole("dialog")).not.toBeInTheDocument();
  });

  it("navigates back once when the overlay is closed", async () => {
    const back = vi.spyOn(globalThis.history, "back").mockImplementation(() => undefined);
    setStageOverlay("primary", "dev-api");
    await render(LandscapeOverview, baseProps);

    await page.getByTestId("side-panel-close").click();

    expect(back).toHaveBeenCalledOnce();
  });

  it("shallow-routes an ordinary stage-card click to its canonical URL", async () => {
    await render(LandscapeOverview, baseProps);

    const card = page.getByRole("link", { name: "View details for stage dev-api in Primary" });
    card
      .element()
      .dispatchEvent(new MouseEvent("click", { bubbles: true, button: 0, cancelable: true }));

    expect(navigation.pushState).toHaveBeenCalledWith(
      "/projects/payments/landscape/primary/stages/dev-api",
      {
        overlayOrigin: "landscape",
        stageOverlay: {
          landscapeId: "primary",
          projectId: "payments",
          stageId: "dev-api",
        },
      },
    );
  });

  it("does not intercept a modified stage-card click", async () => {
    await render(LandscapeOverview, baseProps);

    const card = page
      .getByRole("link", { name: "View details for stage dev-api in Primary" })
      .element();
    card.addEventListener("click", (event) => event.preventDefault());
    card.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, ctrlKey: true }));

    expect(navigation.pushState).not.toHaveBeenCalled();
  });

  it("preserves the embedded flag in the canonical card URL", async () => {
    await render(LandscapeOverview, { ...baseProps, embedded: true });

    await expect
      .element(page.getByRole("link", { name: "View details for stage dev-api in Primary" }))
      .toHaveAttribute("href", "/projects/payments/landscape/primary/stages/dev-api?embedded=1");
  });

  it("links from the overlay to the canonical full page", async () => {
    setStageOverlay("primary", "dev-api");
    await render(LandscapeOverview, baseProps);

    await expect
      .element(page.getByRole("link", { name: "Open full page" }))
      .toHaveAttribute("href", "/projects/payments/landscape/primary/stages/dev-api");
  });

  it("selects a stage by landscape and stage id", async () => {
    const secondaryStage = { ...stage, landscapeId: "secondary" };
    setStageOverlay("secondary", "dev-api");
    await render(LandscapeOverview, {
      ...baseProps,
      landscapes: [...landscapes, { id: "secondary", name: "Secondary" }],
      stages: [stage, secondaryStage],
    });

    const primary = page.getByRole("link", {
      name: "View details for stage dev-api in Primary",
    });
    const secondary = page.getByRole("link", {
      name: "View details for stage dev-api in Secondary",
    });
    await vi.waitFor(() => {
      expect((primary.element() as HTMLElement).classList.contains("stage-card--selected")).toBe(
        false,
      );
      expect((secondary.element() as HTMLElement).classList.contains("stage-card--selected")).toBe(
        true,
      );
    });
  });
});

describe("<LandscapeOverview> promotion overlay", () => {
  const promotionConfig: VectorPromotionConfig = {
    id: "dev-to-prod",
    promotions: [
      {
        id: "promo-1",
        source: { kind: "Stage", landscape: "primary", name: "dev-api" },
        status: "InProgress",
        target: { kind: "Stage", landscape: "primary", name: "prod-api" },
        vector: "registry.example.com/delivery/vector:2.0.0",
      },
    ],
    source: { kind: "Stage", landscape: "primary", name: "dev-api" },
    target: { kind: "Stage", landscape: "primary", name: "prod-api" },
  };

  const promotionProps = {
    ...baseProps,
    promotionConfigs: [promotionConfig],
    stages: [stage, rolledOutStage],
  };

  const promotionId = "dev-to-prod";

  it("keeps the side panel closed with no selection", async () => {
    await render(LandscapeOverview, promotionProps);

    await expect.element(page.getByTestId("side-panel")).not.toBeVisible();
  });

  it("opens the same promotion-titled detail presentation as the promotions list", async () => {
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, promotionProps);

    await expect.element(page.getByRole("dialog", { name: "promo-1" })).toBeVisible();
    const details = page.getByTestId("promotion-details");
    await expect.element(details).toBeVisible();
    await expect.element(page.getByRole("heading", { name: "Artifact Changes" })).toBeVisible();
    await expect.element(page.getByRole("heading", { name: "Feature Toggles" })).toBeVisible();
    await expect.element(page.getByRole("heading", { name: "Info" })).toBeVisible();
    await expect.element(page.getByRole("region", { name: "Promotion flow" })).toBeVisible();
    await expect.element(page.getByRole("heading", { name: "Gates" })).toBeVisible();
  });

  it.each([
    { iconName: "history", label: "Waiting", status: "Waiting", tone: "queued" },
    { iconName: "arrow-right", label: "Ready", status: "Ready", tone: "queued" },
    { iconName: "synchronize", label: "In progress", status: "InProgress", tone: "promoting" },
    { iconName: "media-pause", label: "Blocked", status: "Blocked", tone: "error" },
    { iconName: "accept", label: "Succeeded", status: "Succeeded", tone: "healthy" },
    { iconName: "decline", label: "Rejected", status: "Rejected", tone: "error" },
    { iconName: "redo", label: "Superseded", status: "Superseded", tone: "neutral" },
    { iconName: "question-mark", label: "Unknown", status: undefined, tone: "unknown" },
  ] as const)(
    "shows $label on the connection and opens that promotion",
    async ({ status, label, tone, iconName }) => {
      await page.viewport(1200, 800);
      setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
      await render(LandscapeOverview, {
        ...promotionProps,
        promotionConfigs: [
          {
            ...promotionConfig,
            promotions: [{ ...promotionConfig.promotions[0]!, status }],
          },
        ],
      });

      const edge = page.getByRole("button", {
        name: `View promotion details from dev-api to prod-api: ${label}`,
      });
      await expect.element(edge).toBeVisible();
      const badge = edge.element().querySelector<HTMLElement>(".badge")!;
      await expect.element(badge).toBeVisible();
      await expect.element(badge).toHaveTextContent(label);
      await expect.element(badge).toHaveAttribute("data-status", tone);
      const icon = badge.querySelector<HTMLElement>("ui5-icon")!;
      await expect.element(icon).toHaveAttribute("name", iconName);
      await expect.element(icon).toBeVisible();
      expect(getComputedStyle(icon).color).toBe(getComputedStyle(badge).color);
      const path = edge.element().querySelector<SVGPathElement>(".svelte-flow__edge-path")!;
      expect(getComputedStyle(path).stroke).not.toBe("none");
      expect(getComputedStyle(markerShape(path)).fill).toBe(getComputedStyle(path).stroke);
      expect(getComputedStyle(markerShape(path)).stroke).toBe(getComputedStyle(path).stroke);
      await expect.element(page.getByRole("dialog", { name: "promo-1" })).toBeVisible();
      await expect.element(page.getByRole("link", { name: "Open in Promotions" })).toBeVisible();
      expect(navigation.goto).not.toHaveBeenCalled();
    },
  );

  it("shows a neutral, non-focusable connection when no promotions exist", async () => {
    await page.viewport(1200, 800);
    await render(LandscapeOverview, {
      ...promotionProps,
      promotionConfigs: [{ ...promotionConfig, promotions: [] }],
    });
    const edge = page.getByRole("img", {
      name: "Promotion from dev-api to prod-api: No promotions yet",
    });
    await expect.element(edge).toBeVisible();
    await expect.element(edge).not.toHaveAttribute("tabindex");
    await expect
      .element(edge.element().querySelector<HTMLElement>(".badge")!)
      .toHaveTextContent("No promotions yet");
    edge.element().dispatchEvent(new MouseEvent("click", { bubbles: true }));
    expect(navigation.goto).not.toHaveBeenCalled();
  });

  it.each([600, 800, 1200])(
    "keeps the empty label above the fully visible arrow at viewport %s",
    async (width) => {
      await page.viewport(width, 800);
      const rendered = await render(LandscapeOverview, {
        ...promotionProps,
        promotionConfigs: [{ ...promotionConfig, promotions: [] }],
      });
      rendered.container.style.height = "700px";
      const edge = page.getByRole("img", {
        name: "Promotion from dev-api to prod-api: No promotions yet",
      });
      await expect.element(edge).toBeVisible();
      const path = edge.element().querySelector<SVGPathElement>(".svelte-flow__edge-path")!;
      const badge = edge.element().querySelector<HTMLElement>(".badge")!;
      const sourceCard = page
        .getByRole("link", { name: "View details for stage dev-api in Primary" })
        .element();
      const targetCard = page
        .getByRole("link", { name: "View details for stage prod-api in Primary" })
        .element();
      const transform = path.getScreenCTM()!;
      const end = path.getPointAtLength(path.getTotalLength()).matrixTransform(transform);
      const sourceBounds = sourceCard.getBoundingClientRect();
      const targetBounds = targetCard.getBoundingClientRect();
      const badgeBounds = badge.getBoundingClientRect();
      expect.soft(targetBounds.left - end.x).toBeGreaterThanOrEqual(-1);
      expect.soft(targetBounds.left - end.x).toBeLessThanOrEqual(1);
      expect.soft(badgeBounds.left - sourceBounds.right).toBeGreaterThanOrEqual(12 * transform.a);
      expect.soft(targetBounds.left - badgeBounds.right).toBeGreaterThanOrEqual(12 * transform.a);
      expect.soft(end.y - badgeBounds.bottom).toBeGreaterThanOrEqual(4 * transform.a);
      const canvas = page.getByTestId("landscape-flow").element();
      expect
        .soft(getComputedStyle(badge).backgroundColor)
        .toBe(getComputedStyle(canvas).backgroundColor);
      expect.soft(getComputedStyle(markerShape(path)).fill).toBe(getComputedStyle(path).stroke);
    },
  );

  it("presents rejection overrides as rejected and without approval actions", async () => {
    await page.viewport(1200, 800);
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, {
      ...promotionProps,
      promotionConfigs: [
        {
          ...promotionConfig,
          promotions: [
            {
              ...promotionConfig.promotions[0]!,
              gates: [{ state: "Pending", type: "explicit-approval.konfidence.cloud" }],
              override: {
                reason: "no",
                setAt: "2026-01-01T00:00:00Z",
                setBy: "user",
                type: "Reject",
              },
              status: "Waiting",
            },
          ],
        },
      ],
    });
    await expect
      .element(
        page.getByRole("button", {
          name: "View promotion details from dev-api to prod-api: Rejected",
        }),
      )
      .toBeVisible();
    await expect.element(page.getByRole("dialog", { name: "promo-1" })).toBeVisible();
    await expect
      .element(page.getByRole("button", { exact: true, name: "Approve" }))
      .not.toBeInTheDocument();
  });

  it("updates the connection and keeps details open when an open promotion succeeds", async () => {
    await page.viewport(1200, 800);
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    const rendered = await render(LandscapeOverview, promotionProps);
    await expect
      .element(
        page.getByRole("button", {
          name: "View promotion details from dev-api to prod-api: In progress",
        }),
      )
      .toBeVisible();

    await rendered.rerender({
      ...promotionProps,
      promotionConfigs: [
        {
          ...promotionConfig,
          promotions: [{ ...promotionConfig.promotions[0]!, status: "Succeeded" }],
        },
      ],
    });
    const edge = page.getByRole("button", {
      name: "View promotion details from dev-api to prod-api: Succeeded",
    });
    await expect.element(edge).toBeVisible();
    await expect
      .element(edge.element().querySelector<HTMLElement>(".badge")!)
      .toHaveAttribute("data-status", "healthy");
    const path = edge.element().querySelector<SVGPathElement>(".svelte-flow__edge-path")!;
    expect(getComputedStyle(markerShape(path)).fill).toBe(getComputedStyle(path).stroke);
    await expect.element(page.getByRole("dialog", { name: "promo-1" })).toBeVisible();
    expect(navigation.goto).not.toHaveBeenCalled();
  });

  it("retains the status colour when selected and focused", async () => {
    await page.viewport(1200, 800);
    const rendered = await render(LandscapeOverview, promotionProps);
    const edge = page.getByRole("button", {
      name: "View promotion details from dev-api to prod-api: In progress",
    });
    await expect.element(edge).toBeVisible();
    const path = edge.element().querySelector<SVGPathElement>(".svelte-flow__edge-path")!;
    const originalStroke = getComputedStyle(path).stroke;
    (edge.element() as SVGElement).focus();
    expect(getComputedStyle(path).stroke).toBe(originalStroke);
    expect(getComputedStyle(markerShape(path)).fill).toBe(originalStroke);

    await rendered.unmount();
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, promotionProps);
    await vi.waitFor(() => expect(edge.element().classList.contains("selected")).toBe(true));
    const selectedPath = edge.element().querySelector<SVGPathElement>(".svelte-flow__edge-path")!;
    expect(getComputedStyle(selectedPath).stroke).toBe(originalStroke);
    expect(getComputedStyle(markerShape(selectedPath)).fill).toBe(originalStroke);
    expect(getComputedStyle(selectedPath).strokeWidth).toBe("3.5px");
  });

  it.each(["Enter", " "])("opens a finished promotion with %s", async (key) => {
    await page.viewport(1200, 800);
    await render(LandscapeOverview, {
      ...promotionProps,
      promotionConfigs: [
        {
          ...promotionConfig,
          promotions: [{ ...promotionConfig.promotions[0]!, status: "Succeeded" }],
        },
      ],
    });
    const edge = page.getByRole("button", {
      name: "View promotion details from dev-api to prod-api: Succeeded",
    });
    await expect.element(edge).toBeVisible();
    edge.element().dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, key }));
    await vi.waitFor(() => expect(navigation.goto).toHaveBeenCalledOnce());
    expect(new URL(navigation.goto.mock.calls[0]![0]).searchParams.get("promotion")).toBe(
      promotionId,
    );
  });

  it("opens finished promotion details by clicking its status badge", async () => {
    await page.viewport(1200, 800);
    const rendered = await render(LandscapeOverview, {
      ...promotionProps,
      promotionConfigs: [
        {
          ...promotionConfig,
          promotions: [{ ...promotionConfig.promotions[0]!, status: "Succeeded" }],
        },
      ],
    });
    rendered.container.style.height = "700px";
    const edge = page.getByRole("button", {
      name: "View promotion details from dev-api to prod-api: Succeeded",
    });
    await expect.element(edge).toBeVisible();
    await page.getByText("Succeeded", { exact: true }).click();
    await vi.waitFor(() => expect(navigation.goto).toHaveBeenCalledOnce());
    expect(new URL(navigation.goto.mock.calls[0]![0]).searchParams.get("promotion")).toBe(
      promotionId,
    );
  });

  it("opens promotion details with Enter from an accessible edge button", async () => {
    await page.viewport(1200, 800);
    await render(LandscapeOverview, promotionProps);

    const edge = page.getByRole("button", {
      name: "View promotion details from dev-api to prod-api: In progress",
    });
    await expect.element(edge).toBeInTheDocument();
    edge.element().dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, key: "Enter" }));

    await vi.waitFor(() => expect(navigation.goto).toHaveBeenCalledOnce());
    const [next] = navigation.goto.mock.calls[0]!;
    expect(new URL(next).searchParams.get("promotion")).toBe(promotionId);
  });

  it("orders unframed Info before artifact changes and feature toggles in a narrow drawer", async () => {
    await page.viewport(1200, 800);
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, promotionProps);
    const resizer = page.getByTestId("side-panel-resizer");
    resizer.element().dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, key: "End" }));
    await expect.element(resizer).toHaveAttribute("aria-valuenow", "360");
    await expect.element(page.getByRole("heading", { name: "Feature Toggles" })).toBeVisible();

    const artifacts = page
      .getByRole("region", { name: "Artifact changes" })
      .element()
      .getBoundingClientRect();
    const toggles = page
      .getByRole("region", { name: "Feature changes" })
      .element()
      .getBoundingClientRect();
    const info = page
      .getByRole("region", { name: "Promotion information" })
      .element()
      .getBoundingClientRect();
    expect(toggles.top).toBeGreaterThanOrEqual(artifacts.bottom);
    expect(artifacts.top).toBeGreaterThanOrEqual(info.bottom);
    expect(toggles.left).toBeCloseTo(artifacts.left, 0);
    expect(info.left).toBeCloseTo(artifacts.left, 0);
    const infoStyle = getComputedStyle(
      page.getByRole("region", { name: "Promotion information" }).element(),
    );
    expect(infoStyle.backgroundColor).toBe("rgba(0, 0, 0, 0)");
    expect(infoStyle.borderTopWidth).toBe("0px");
    expect(infoStyle.borderRadius).toBe("0px");
    expect(infoStyle.paddingLeft).toBe("0px");
  });

  it("closes promotion details when blank canvas is clicked", async () => {
    await page.viewport(1200, 800);
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, promotionProps);

    const pane = document.querySelector<HTMLElement>(".svelte-flow__pane")!;
    pane.dispatchEvent(new MouseEvent("click", { bubbles: true }));

    await vi.waitFor(() => expect(navigation.goto).toHaveBeenCalledOnce());
    const [next] = navigation.goto.mock.calls[0]!;
    expect(new URL(next).searchParams.has("promotion")).toBe(false);
  });

  it("uses a non-modal drawer on desktop and converts it to full-width modal on mobile", async () => {
    await page.viewport(1200, 800);
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, promotionProps);
    const dialog = page.getByTestId("side-panel");
    await expect.element(dialog).toHaveAttribute("aria-modal", "false");

    await page.viewport(390, 700);
    await expect.element(dialog).toHaveAttribute("aria-modal", "true");
    await expect.element(dialog).toBeVisible();
    expect(dialog.element().getBoundingClientRect().width).toBeCloseTo(390, 0);
    await expect.element(page.getByTestId("side-panel-resizer")).not.toBeVisible();
  });

  it("does not open the side panel for an unknown promotion id", async () => {
    setUrl("?promotion=missing");
    await render(LandscapeOverview, promotionProps);

    await expect.element(page.getByTestId("side-panel")).not.toBeVisible();
  });

  it("highlights both stages connected by the selected promotion", async () => {
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, promotionProps);

    const sourceCard = page
      .getByRole("link", { name: "View details for stage dev-api in Primary" })
      .element() as HTMLElement;
    const targetCard = page
      .getByRole("link", { name: "View details for stage prod-api in Primary" })
      .element() as HTMLElement;
    await vi.waitFor(() => {
      expect(sourceCard.classList.contains("stage-card--selected")).toBe(true);
      expect(targetCard.classList.contains("stage-card--selected")).toBe(true);
    });
  });

  it("clears the promotion param when the drawer is closed", async () => {
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, promotionProps);

    const dialog = page.getByRole("dialog", { name: "promo-1" });
    await expect.element(dialog).toBeVisible();
    (dialog.getByTestId("side-panel-close").element() as HTMLButtonElement).click();

    expect(navigation.goto).toHaveBeenCalled();
    const [next, options] = navigation.goto.mock.calls[0]!;
    expect(new URL(next).searchParams.has("promotion")).toBe(false);
    expect(options).toEqual({ replace: true, reset: false });
  });

  it("shows only promotion details and no full-page action for a promotion selection", async () => {
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, promotionProps);

    await expect.element(page.getByTestId("side-panel")).toBeVisible();
    await expect.element(page.getByTestId("promotion-details")).toBeVisible();
    await expect
      .element(page.getByRole("region", { name: "Target version" }))
      .not.toBeInTheDocument();
    await expect
      .element(page.getByRole("link", { name: "Open full page" }))
      .not.toBeInTheDocument();
  });

  it.each([false, true])(
    "links to the displayed promotion from the footer, embedded=%s",
    async (embedded) => {
      setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
      await render(LandscapeOverview, { ...promotionProps, embedded });

      const link = page.getByRole("link", { name: "Open in Promotions" });
      await expect.element(link).toBeVisible();
      await expect
        .element(link)
        .toHaveAttribute(
          "href",
          `/projects/payments/promotions?promotionId=promo-1${embedded ? "&embedded=1" : ""}`,
        );
      expect(link.element().closest("footer")).not.toBeNull();
    },
  );

  it("keeps approval actions beside the promotions link for actionable promotions", async () => {
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    await render(LandscapeOverview, {
      ...promotionProps,
      promotionConfigs: [
        {
          ...promotionConfig,
          promotions: [
            {
              ...promotionConfig.promotions[0]!,
              gates: [{ state: "Pending", type: "explicit-approval.konfidence.cloud" }],
              status: "Waiting",
            },
          ],
        },
      ],
    });

    const link = page.getByRole("link", { name: "Open in Promotions" });
    await expect.element(link).toBeVisible();
    const footer = link.element().closest("footer")!;
    expect(footer.querySelectorAll("button")).toHaveLength(3);
    expect(footer.textContent).toContain("Approve");
    expect(footer.textContent).toContain("Reject");
    await expect
      .element(page.getByRole("button", { name: "More promotion actions" }))
      .toBeVisible();
  });

  it("selects a promotion immediately without closing the stage panel", async () => {
    await page.viewport(1200, 800);
    setStageOverlay("primary", "dev-api");
    await render(LandscapeOverview, promotionProps);
    let edge: Element | null = null;
    await vi.waitFor(() => {
      edge = document.querySelector(".svelte-flow__edge[data-id='dev-to-prod']");
      expect(edge).not.toBeNull();
    });

    edge!.dispatchEvent(new MouseEvent("click", { bubbles: true, button: 0 }));
    expect(navigation.goto).toHaveBeenCalledOnce();
    const sidePanel = page.getByTestId("side-panel").element();
    await expect.element(sidePanel).toHaveAttribute("data-state", "open");
    const [next, options] = navigation.goto.mock.calls[0]!;
    expect(new URL(next).searchParams.get("promotion")).toBe(promotionId);
    expect(options?.replace).toBe(true);
  });

  it("selects a stage immediately without closing promotion details", async () => {
    await page.viewport(1200, 800);
    setUrl(`?promotion=${encodeURIComponent(promotionId)}`);
    appState.page.state = { overlayOrigin: "landscape" };
    await render(LandscapeOverview, promotionProps);
    const stageCard = page.getByRole("link", {
      name: "View details for stage dev-api in Primary",
    });

    stageCard
      .element()
      .dispatchEvent(new MouseEvent("click", { bubbles: true, button: 0, cancelable: true }));
    expect(navigation.replaceState).toHaveBeenCalledOnce();
    await expect.element(page.getByTestId("side-panel")).toHaveAttribute("data-state", "open");
    expect(navigation.replaceState.mock.calls[0]![0]).toBe(
      "/projects/payments/landscape/primary/stages/dev-api",
    );
  });
});
