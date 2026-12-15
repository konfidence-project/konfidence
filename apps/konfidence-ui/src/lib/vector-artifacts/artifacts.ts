import type { ArtifactDeployment, VectorComponent } from "#lib/konfidence-api/types.ts";
import type { StatusTone } from "#lib/components/table-cells/status-cell.types.ts";

type ArtifactDeploymentStatus = ArtifactDeployment["status"];
type ArtifactStatusBadge = Readonly<{ label: string; tone: StatusTone }>;

interface ArtifactRow {
  name: string;
  version: string;
  deployments: readonly ArtifactDeployment[];
  /** Badge to show; undefined when deployments are unavailable. */
  status: ArtifactStatusBadge | undefined;
  /** Least advanced deployment status; undefined without deployments. */
  rawStatus: ArtifactDeploymentStatus | undefined;
  reused: boolean;
}

interface ToArtifactRowsInput {
  components?: readonly VectorComponent[];
  /** Undefined when deployments are unavailable (loading or failed). */
  deployments?: readonly ArtifactDeployment[];
  vectorDeploymentId?: string;
}

const PROGRESS: readonly ArtifactDeploymentStatus[] = [
  "ArtifactFetched",
  "ArtifactDeployed",
  "AppHealthy",
  "Ready",
];

const SUCCESSFUL: ArtifactStatusBadge = { label: "Successful", tone: "healthy" };
const IN_PROGRESS: ArtifactStatusBadge = { label: "In progress", tone: "deploying" };
const NOT_DEPLOYED: ArtifactStatusBadge = { label: "Not deployed", tone: "queued" };

const leastAdvanced = (
  deployments: readonly ArtifactDeployment[],
): ArtifactDeploymentStatus | undefined =>
  PROGRESS.find((status) => deployments.some((deployment) => deployment.status === status));

const badge = (
  deployments: readonly ArtifactDeployment[] | undefined,
  rawStatus: ArtifactDeploymentStatus | undefined,
): ArtifactStatusBadge | undefined => {
  if (!deployments) {
    return undefined;
  }
  if (!rawStatus) {
    return NOT_DEPLOYED;
  }
  return rawStatus === "Ready" ? SUCCESSFUL : IN_PROGRESS;
};

// Artifact repositories are always empty in the API, so name and version identify an artifact.
const artifactKey = (name: string, version: string): string => JSON.stringify([name, version]);

interface ArtifactGroup {
  name: string;
  version: string;
  deployments: ArtifactDeployment[];
}

const groupByArtifact = (
  components: readonly VectorComponent[],
  deployments: readonly ArtifactDeployment[],
): ArtifactGroup[] => {
  // Map insertion order keeps vector order, with unmatched deployments appended.
  const groups = new Map<string, ArtifactGroup>();
  for (const { componentName, version } of components) {
    groups.set(artifactKey(componentName, version), {
      deployments: [],
      name: componentName,
      version,
    });
  }
  for (const deployment of deployments) {
    const { componentName: name, componentVersion: version } = deployment.artifact;
    const key = artifactKey(name, version);
    const group = groups.get(key) ?? { deployments: [], name, version };
    group.deployments.push(deployment);
    groups.set(key, group);
  }
  return [...groups.values()];
};

/**
 * Merges vector content and artifact deployments into one row per artifact: vector
 * components in vector order, followed by deployments without a vector entry.
 */
const toArtifactRows = ({
  components = [],
  deployments,
  vectorDeploymentId,
}: ToArtifactRowsInput): ArtifactRow[] =>
  groupByArtifact(components, deployments ?? []).map(({ name, version, deployments: matching }) => {
    const rawStatus = leastAdvanced(matching);
    return {
      deployments: matching,
      name,
      rawStatus,
      reused: matching.some((deployment) =>
        deployment.vectorDeploymentIds.some((id) => id !== vectorDeploymentId),
      ),
      status: badge(deployments, rawStatus),
      version,
    };
  });

export { toArtifactRows };
export type { ArtifactRow };
