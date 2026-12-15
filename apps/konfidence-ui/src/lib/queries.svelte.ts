import { createQuery, fail, succeed } from "svelte-tiny-query";

import { getApiClient } from "#lib/konfidence-api/client-instance.ts";
import { getStage } from "#lib/konfidence-api/stages.ts";
import type {
  ArtifactDeployment,
  Landscape,
  Project,
  Stage,
  VectorContent,
  VectorDeployment,
  VectorDiff,
  VectorPromotionConfig,
} from "#lib/konfidence-api/types.ts";
import { getVectorDeployment } from "#lib/konfidence-api/vector-deployments.ts";
import type { StageReference } from "#lib/konfidence-api/stages.ts";
import type { VectorDeploymentReference } from "#lib/konfidence-api/vector-deployments.ts";
import { getVectorDiff } from "#lib/konfidence-api/vector-diff.ts";
import type { VectorDiffReference } from "#lib/konfidence-api/vector-diff.ts";
import { getVectorContent } from "#lib/konfidence-api/vector-content.ts";
import type { VectorContentReference } from "#lib/konfidence-api/vector-content.ts";

interface ProjectScope {
  [key: string]: string | undefined;
  projectId: string;
}

interface QueryError {
  message: string;
  status?: number;
}

interface LandscapeFilter {
  [key: string]: string | undefined;
  projectId: string;
  landscapeId?: string;
}

interface ArtifactDeploymentFilter extends LandscapeFilter {
  vectorDeploymentId?: string;
}

const AUTHENTICATED_QUERY_ROOT = "authenticated";

// fail(...) populates the query error state for API failures.
const LANDSCAPES_UNAVAILABLE = "Landscapes are currently unavailable.";
const PROJECTS_UNAVAILABLE = "Projects are currently unavailable.";
const STAGES_UNAVAILABLE = "Stages are currently unavailable.";
const STAGE_UNAVAILABLE = "Stage is currently unavailable.";
const VECTOR_DEPLOYMENTS_UNAVAILABLE = "Vector deployments are currently unavailable.";
const VECTOR_DEPLOYMENT_UNAVAILABLE = "Vector deployment is currently unavailable.";
const ARTIFACT_DEPLOYMENTS_UNAVAILABLE = "Artifact deployments are currently unavailable.";
const VECTOR_PROMOTION_CONFIGS_UNAVAILABLE = "Vector promotion configs are currently unavailable.";
const VECTOR_CONTENT_UNAVAILABLE = "Vector content is currently unavailable.";

const useProjects = createQuery<QueryError, string, readonly Project[]>(
  (email) => [AUTHENTICATED_QUERY_ROOT, "projects", email],
  async (_email, signal) => {
    try {
      const { data, error, response } = await getApiClient().GET("/v1/projects", { signal });
      if (error || !response.ok || !data?.data) {
        return fail<QueryError>({ message: PROJECTS_UNAVAILABLE, status: response.status });
      }
      return succeed<readonly Project[]>(data.data);
    } catch {
      return fail<QueryError>({ message: PROJECTS_UNAVAILABLE });
    }
  },
);

const useLandscapes = createQuery<QueryError, ProjectScope, readonly Landscape[]>(
  (param) => [AUTHENTICATED_QUERY_ROOT, "projects", param.projectId, "landscapes"],
  async ({ projectId }, signal) => {
    try {
      const { data, error, response } = await getApiClient().GET(
        "/v1/projects/{projectId}/landscapes",
        {
          params: { path: { projectId } },
          signal,
        },
      );
      if (error || !response.ok || !data?.data) {
        return fail<QueryError>({ message: LANDSCAPES_UNAVAILABLE, status: response.status });
      }
      return succeed<readonly Landscape[]>(data.data);
    } catch {
      return fail<QueryError>({ message: LANDSCAPES_UNAVAILABLE });
    }
  },
);

const useStages = createQuery<QueryError, LandscapeFilter, readonly Stage[]>(
  (param) =>
    param.landscapeId
      ? [AUTHENTICATED_QUERY_ROOT, "projects", param.projectId, "stages", param.landscapeId]
      : [AUTHENTICATED_QUERY_ROOT, "projects", param.projectId, "stages"],
  async ({ projectId, landscapeId }, signal) => {
    try {
      const { data, error, response } = await getApiClient().GET(
        "/v1/projects/{projectId}/stages",
        {
          params: { path: { projectId }, query: landscapeId ? { landscapeId } : {} },
          signal,
        },
      );
      if (error || !response.ok || !data?.data) {
        return fail<QueryError>({ message: STAGES_UNAVAILABLE, status: response.status });
      }
      return succeed<readonly Stage[]>(data.data);
    } catch {
      return fail<QueryError>({ message: STAGES_UNAVAILABLE });
    }
  },
);

const useStage = createQuery<QueryError, StageReference, Readonly<Stage>>(
  (param) => [
    AUTHENTICATED_QUERY_ROOT,
    "projects",
    param.projectId,
    "landscapes",
    param.landscapeId,
    "stages",
    param.stageId,
  ],
  async (reference, signal) => {
    try {
      const result = await getStage(reference, signal);
      if ("error" in result) {
        return fail<QueryError>({ message: STAGE_UNAVAILABLE, status: result.status });
      }
      return succeed<Readonly<Stage>>(result.data);
    } catch {
      return fail<QueryError>({ message: STAGE_UNAVAILABLE });
    }
  },
);

const promotionConfigsKey = (projectId: string): string[] => [
  AUTHENTICATED_QUERY_ROOT,
  "projects",
  projectId,
  "vectorPromotionConfigs",
];

const useVectorPromotionConfigs = createQuery<
  QueryError,
  ProjectScope,
  readonly VectorPromotionConfig[]
>(
  (param) => promotionConfigsKey(param.projectId),
  async ({ projectId }, signal) => {
    try {
      const { data, error, response } = await getApiClient().GET(
        "/v1/projects/{projectId}/vectorPromotionConfigs",
        {
          params: { path: { projectId } },
          signal,
        },
      );
      if (error || !response.ok || !data?.data) {
        return fail<QueryError>({
          message: VECTOR_PROMOTION_CONFIGS_UNAVAILABLE,
          status: response.status,
        });
      }
      return succeed<readonly VectorPromotionConfig[]>(data.data);
    } catch {
      return fail<QueryError>({ message: VECTOR_PROMOTION_CONFIGS_UNAVAILABLE });
    }
  },
);

const useVectorDiff = createQuery<QueryError, VectorDiffReference, Readonly<VectorDiff>>(
  ({ projectId, left, right }) => [
    AUTHENTICATED_QUERY_ROOT,
    "projects",
    projectId,
    "vectorDiff",
    left,
    right,
    "false",
  ],
  async (reference, signal) => {
    try {
      const result = await getVectorDiff(reference, signal);
      if ("error" in result) {
        return fail<QueryError>({
          message: "Vector changes are currently unavailable.",
          status: result.status,
        });
      }
      return succeed<Readonly<VectorDiff>>(result.data);
    } catch {
      return fail<QueryError>({ message: "Vector changes are currently unavailable." });
    }
  },
  { staleTime: Infinity },
);

const useVectorContent = createQuery<QueryError, VectorContentReference, Readonly<VectorContent>>(
  ({ projectId, ref }) => [AUTHENTICATED_QUERY_ROOT, "projects", projectId, "vectorContent", ref],
  async (reference, signal) => {
    try {
      const result = await getVectorContent(reference, signal);
      if ("error" in result) {
        return fail<QueryError>({ message: VECTOR_CONTENT_UNAVAILABLE, status: result.status });
      }
      return succeed<Readonly<VectorContent>>(result.data);
    } catch {
      return fail<QueryError>({ message: VECTOR_CONTENT_UNAVAILABLE });
    }
  },
  // Vector content behind a ref is immutable.
  { staleTime: Infinity },
);

const useVectorDeployments = createQuery<QueryError, LandscapeFilter, readonly VectorDeployment[]>(
  (param) => [
    AUTHENTICATED_QUERY_ROOT,
    "projects",
    param.projectId,
    "vectorDeployments",
    param.landscapeId ?? "",
  ],
  async ({ projectId, landscapeId }, signal) => {
    try {
      const { data, error, response } = await getApiClient().GET(
        "/v1/projects/{projectId}/vectorDeployments",
        {
          params: {
            path: { projectId },
            query: landscapeId ? { landscapeId } : {},
          },
          signal,
        },
      );
      if (error || !response.ok || !data?.data) {
        return fail<QueryError>({
          message: VECTOR_DEPLOYMENTS_UNAVAILABLE,
          status: response.status,
        });
      }
      return succeed<readonly VectorDeployment[]>(data.data);
    } catch {
      return fail<QueryError>({ message: VECTOR_DEPLOYMENTS_UNAVAILABLE });
    }
  },
);

const useVectorDeployment = createQuery<
  QueryError,
  VectorDeploymentReference,
  Readonly<VectorDeployment>
>(
  (param) => [
    AUTHENTICATED_QUERY_ROOT,
    "projects",
    param.projectId,
    "landscapes",
    param.landscapeId,
    "vectorDeployments",
    param.vectorDeploymentId,
  ],
  async (reference, signal) => {
    try {
      const result = await getVectorDeployment(reference, signal);
      if ("error" in result) {
        return fail<QueryError>({
          message: VECTOR_DEPLOYMENT_UNAVAILABLE,
          status: result.status,
        });
      }
      return succeed<Readonly<VectorDeployment>>(result.data);
    } catch {
      return fail<QueryError>({ message: VECTOR_DEPLOYMENT_UNAVAILABLE });
    }
  },
);

const useArtifactDeployments = createQuery<
  QueryError,
  ArtifactDeploymentFilter,
  readonly ArtifactDeployment[]
>(
  (param) => [
    AUTHENTICATED_QUERY_ROOT,
    "projects",
    param.projectId,
    "artifactDeployments",
    param.landscapeId ?? "",
    param.vectorDeploymentId ?? "",
  ],
  async ({ projectId, landscapeId, vectorDeploymentId }, signal) => {
    const query = {
      ...(landscapeId ? { landscapeId } : {}),
      ...(vectorDeploymentId ? { vectorDeploymentId } : {}),
    };
    try {
      const { data, error, response } = await getApiClient().GET(
        "/v1/projects/{projectId}/artifactDeployments",
        {
          params: { path: { projectId }, query },
          signal,
        },
      );
      if (error || !response.ok || !data?.data) {
        return fail<QueryError>({
          message: ARTIFACT_DEPLOYMENTS_UNAVAILABLE,
          status: response.status,
        });
      }
      return succeed<readonly ArtifactDeployment[]>(data.data);
    } catch {
      return fail<QueryError>({ message: ARTIFACT_DEPLOYMENTS_UNAVAILABLE });
    }
  },
);

export {
  promotionConfigsKey,
  useVectorDiff,
  useVectorContent,
  AUTHENTICATED_QUERY_ROOT,
  useArtifactDeployments,
  useLandscapes,
  useProjects,
  useStages,
  useStage,
  useVectorDeployment,
  useVectorDeployments,
  useVectorPromotionConfigs,
};
