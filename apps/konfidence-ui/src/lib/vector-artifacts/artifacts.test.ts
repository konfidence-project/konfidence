import { describe, expect, it } from "vitest";
import type { ArtifactDeployment } from "#lib/konfidence-api/types.ts";
import { toArtifactRows } from "./artifacts.ts";

const CURRENT = "dev-us30-v4";

interface DeploymentInput {
  componentName: string;
  componentVersion: string;
  id?: string;
  status?: ArtifactDeployment["status"];
  vectorDeploymentIds?: string[];
}

const deployment = ({
  componentName,
  componentVersion,
  id = `${componentName}-${componentVersion}`,
  status = "Ready",
  vectorDeploymentIds = [CURRENT],
}: DeploymentInput): ArtifactDeployment => ({
  artifact: { componentName, componentVersion, repository: "" },
  id,
  landscapeId: "development",
  stageIds: ["dev-us30"],
  status,
  vectorDeploymentIds,
});

describe("toArtifactRows", () => {
  it("lists vector components in vector order without a status when deployments are unavailable", () => {
    const rows = toArtifactRows({
      components: [
        { componentName: "payments-ui", version: "2.0.0" },
        { componentName: "payments-api", version: "1.12.3" },
      ],
      vectorDeploymentId: CURRENT,
    });

    expect(rows).toEqual([
      {
        deployments: [],
        name: "payments-ui",
        rawStatus: undefined,
        reused: false,
        status: undefined,
        version: "2.0.0",
      },
      {
        deployments: [],
        name: "payments-api",
        rawStatus: undefined,
        reused: false,
        status: undefined,
        version: "1.12.3",
      },
    ]);
  });

  it("matches deployments by component name and version and maps their status to a badge", () => {
    const ready = deployment({ componentName: "payments-api", componentVersion: "1.12.3" });
    const fetched = deployment({
      componentName: "payments-ui",
      componentVersion: "2.0.0",
      status: "ArtifactFetched",
    });
    const otherVersion = deployment({ componentName: "worker", componentVersion: "0.9.0" });
    const rows = toArtifactRows({
      components: [
        { componentName: "payments-api", version: "1.12.3" },
        { componentName: "payments-ui", version: "2.0.0" },
        { componentName: "worker", version: "1.0.0" },
      ],
      deployments: [fetched, otherVersion, ready],
      vectorDeploymentId: CURRENT,
    });

    expect(rows.slice(0, 3)).toEqual([
      {
        deployments: [ready],
        name: "payments-api",
        rawStatus: "Ready",
        reused: false,
        status: { label: "Successful", tone: "healthy" },
        version: "1.12.3",
      },
      {
        deployments: [fetched],
        name: "payments-ui",
        rawStatus: "ArtifactFetched",
        reused: false,
        status: { label: "In progress", tone: "deploying" },
        version: "2.0.0",
      },
      {
        deployments: [],
        name: "worker",
        rawStatus: undefined,
        reused: false,
        status: { label: "Not deployed", tone: "queued" },
        version: "1.0.0",
      },
    ]);
  });

  it("appends deployments without a vector entry as regular rows after the vector components", () => {
    const extra = deployment({ componentName: "legacy-job", componentVersion: "0.1.0" });
    const rows = toArtifactRows({
      components: [{ componentName: "payments-api", version: "1.12.3" }],
      deployments: [extra],
      vectorDeploymentId: CURRENT,
    });

    expect(rows.map(({ name, version, status }) => [name, version, status?.label])).toEqual([
      ["payments-api", "1.12.3", "Not deployed"],
      ["legacy-job", "0.1.0", "Successful"],
    ]);
  });

  it("combines several deployments of one artifact into one row with the least advanced status", () => {
    const deployments = [
      deployment({
        componentName: "payments-api",
        componentVersion: "1.12.3",
        id: "a",
        status: "Ready",
      }),
      deployment({
        componentName: "payments-api",
        componentVersion: "1.12.3",
        id: "b",
        status: "ArtifactDeployed",
      }),
      deployment({
        componentName: "payments-api",
        componentVersion: "1.12.3",
        id: "c",
        status: "AppHealthy",
      }),
    ];
    const [row] = toArtifactRows({
      components: [{ componentName: "payments-api", version: "1.12.3" }],
      deployments,
      vectorDeploymentId: CURRENT,
    });

    expect(row?.deployments.map(({ id }) => id)).toEqual(["a", "b", "c"]);
    expect(row?.rawStatus).toBe("ArtifactDeployed");
    expect(row?.status).toEqual({ label: "In progress", tone: "deploying" });
  });

  it("marks an artifact as reused when one of its deployments belongs to another vector deployment", () => {
    const rows = toArtifactRows({
      components: [
        { componentName: "shared", version: "1.0.0" },
        { componentName: "own", version: "1.0.0" },
        { componentName: "missing", version: "1.0.0" },
      ],
      deployments: [
        deployment({ componentName: "shared", componentVersion: "1.0.0", id: "s1" }),
        deployment({
          componentName: "shared",
          componentVersion: "1.0.0",
          id: "s2",
          vectorDeploymentIds: [CURRENT, "test-eu20-v2"],
        }),
        deployment({ componentName: "own", componentVersion: "1.0.0" }),
      ],
      vectorDeploymentId: CURRENT,
    });

    expect(rows.map(({ name, reused }) => [name, reused])).toEqual([
      ["shared", true],
      ["own", false],
      ["missing", false],
    ]);
  });

  it("builds the list from deployments alone when the vector content is unavailable", () => {
    const rows = toArtifactRows({
      deployments: [
        deployment({ componentName: "payments-api", componentVersion: "1.12.3" }),
        deployment({
          componentName: "payments-ui",
          componentVersion: "2.0.0",
          status: "AppHealthy",
        }),
      ],
      vectorDeploymentId: CURRENT,
    });

    expect(rows.map(({ name, version, status }) => [name, version, status?.label])).toEqual([
      ["payments-api", "1.12.3", "Successful"],
      ["payments-ui", "2.0.0", "In progress"],
    ]);
  });

  it("shows every artifact as not deployed when the stage version has no vector deployment", () => {
    const rows = toArtifactRows({
      components: [
        { componentName: "payments-api", version: "1.12.3" },
        { componentName: "payments-ui", version: "2.0.0" },
      ],
      deployments: [],
    });

    expect(rows.map(({ status, reused }) => [status, reused])).toEqual([
      [{ label: "Not deployed", tone: "queued" }, false],
      [{ label: "Not deployed", tone: "queued" }, false],
    ]);
  });

  it("returns no rows for an empty vector without deployments", () => {
    expect(
      toArtifactRows({ components: [], deployments: [], vectorDeploymentId: CURRENT }),
    ).toEqual([]);
  });
});
