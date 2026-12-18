import { HTTP_NOT_FOUND } from "#lib/http-status.ts";
import { getApiClient } from "#lib/konfidence-api/client-instance.ts";
import type { VectorContent, VectorDeployment } from "#lib/konfidence-api/types.ts";

/**
 * Content ref of a vector deployment's vector. The API has no original ref on vector
 * deployments; this composition resolves to the same component version, though its text may
 * differ from the original ref.
 */
const vectorRef = ({
  repository,
  componentName,
  componentVersion,
}: VectorDeployment["vector"]): string => `${repository}//${componentName}:${componentVersion}`;

/** Tag of a vector ref: everything after the last `:`. */
const vectorTag = (ref: string): string => ref.slice(ref.lastIndexOf(":") + 1);

type VectorContentReference = Readonly<{ projectId: string; ref: string }>;
type GetVectorContentResult = { data: Readonly<VectorContent> } | { error: true; status: number };

const getVectorContent = async (
  { projectId, ref }: VectorContentReference,
  signal: AbortSignal,
): Promise<GetVectorContentResult> => {
  const result = await getApiClient().GET("/v1/projects/{projectId}/vectors/content", {
    params: { path: { projectId }, query: { refs: [ref] } },
    signal,
  });
  if (result.error || !result.response.ok || !result.data) {
    return { error: true, status: result.response.status };
  }
  // The endpoint echoes each requested ref unchanged, so the entry is matched by the requested ref.
  const content = result.data.data.find((entry) => entry.ref === ref);
  return content ? { data: content } : { error: true, status: HTTP_NOT_FOUND };
};

export { getVectorContent, vectorRef, vectorTag };
export type { VectorContentReference };
