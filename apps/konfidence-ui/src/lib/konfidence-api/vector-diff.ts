import { getApiClient } from "#lib/konfidence-api/client-instance.ts";
import type { VectorDiff } from "#lib/konfidence-api/types.ts";

type VectorDiffReference = Readonly<{ projectId: string; left: string; right: string }>;
type GetVectorDiffResult = { data: Readonly<VectorDiff> } | { error: true; status: number };

const getVectorDiff = async (
  { projectId, left, right }: VectorDiffReference,
  signal: AbortSignal,
): Promise<GetVectorDiffResult> => {
  const result = await getApiClient().GET("/v1/projects/{projectId}/vectors/diff", {
    params: { path: { projectId }, query: { includeUnchanged: "false", left, right } },
    signal,
  });
  if (result.error || !result.response.ok || !result.data) {
    return { error: true, status: result.response.status };
  }
  return { data: result.data };
};

export { getVectorDiff };
export type { VectorDiffReference };
