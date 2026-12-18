import "../../../app.css";
import { page } from "vitest/browser";
import { describe, expect, it, vi } from "vitest";
import { render } from "vitest-browser-svelte";
import type { Stage } from "#lib/konfidence-api/types.ts";
import StageDetails from "./__tests__/StageDetailsFixture.svelte";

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
const baseProps = {
  onRetry: vi.fn(),
  projectId: "payments",
};

describe("<StageDetails>", () => {
  it("renders the loading state", async () => {
    await render(StageDetails, { ...baseProps, status: "loading" });

    await expect.element(page.getByRole("status")).toHaveTextContent("Loading stage details");
  });

  it("renders a retryable API error", async () => {
    const onRetry = vi.fn();
    await render(StageDetails, {
      ...baseProps,
      error: "API request failed with status 503",
      errorStatus: 503,
      onRetry,
      status: "error",
    });

    const alert = page.getByRole("alert");
    await expect.element(alert).toMatchTextContent("Stage details could not be loaded");
    await expect.element(alert).toMatchTextContent("API request failed with status 503");
    await page.getByRole("button", { name: "Retry" }).click();
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("renders a 404 as not found without a retry action", async () => {
    await render(StageDetails, {
      ...baseProps,
      errorStatus: 404,
      stage,
      status: "error",
    });

    await expect.element(page.getByRole("heading", { name: "Stage not found" })).toBeVisible();
    await expect.element(page.getByRole("button", { name: "Retry" })).not.toBeInTheDocument();
  });

  it("renders a 403 as access denied without a retry action", async () => {
    await render(StageDetails, {
      ...baseProps,
      errorStatus: 403,
      status: "error",
    });

    await expect.element(page.getByRole("alert")).toMatchTextContent("Stage access denied");
    await expect.element(page.getByRole("button", { name: "Retry" })).not.toBeInTheDocument();
  });

  it("renders missing stage data as not found", async () => {
    await render(StageDetails, {
      ...baseProps,
      status: "ready",
    });

    await expect.element(page.getByRole("heading", { name: "Stage not found" })).toBeVisible();
  });

  it("renders the default version's overview without page chrome when ready", async () => {
    await render(StageDetails, {
      ...baseProps,
      stage,
      status: "ready",
    });

    await expect
      .element(page.getByRole("button", { name: /^Target version/ }))
      .toHaveAttribute("aria-pressed", "true");
    await expect
      .element(page.getByRole("tab", { name: "Overview" }))
      .toHaveAttribute("aria-selected", "true");
    const target = page.getByRole("region", { name: "Target version" });
    await expect.element(target.getByText("dev-api-v2", { exact: true })).toBeVisible();
    await expect
      .element(page.getByRole("navigation", { name: "Breadcrumb" }))
      .not.toBeInTheDocument();
    await expect
      .element(page.getByRole("heading", { level: 1, name: stage.name }))
      .not.toBeInTheDocument();
  });
});
