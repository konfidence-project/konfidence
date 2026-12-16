import { getApiClient } from "#lib/konfidence-api/client-instance.ts";
import { HTTP_NO_CONTENT } from "#lib/http-status.ts";

type PromotionActionRequest = Readonly<
  { action: "approve" | "revoke-approval" } | { action: "reject" | "bypassGates"; reason: string }
>;
type PromotionAction = PromotionActionRequest["action"];
type PromotionActionReference = Readonly<{ projectId: string; vectorPromotionId: string }>;
type PromotionActionResult = { success: true } | { success: false; status?: number };

const executePromotionAction = async (
  reference: PromotionActionReference,
  request: PromotionActionRequest,
  signal: AbortSignal,
): Promise<PromotionActionResult> => {
  try {
    const options = { params: { path: reference }, signal };
    const { response } =
      "reason" in request
        ? await getApiClient().POST(
            request.action === "reject"
              ? "/v1/projects/{projectId}/vectorPromotions/{vectorPromotionId}/reject"
              : "/v1/projects/{projectId}/vectorPromotions/{vectorPromotionId}/bypassGates",
            {
              ...options,
              body: { reason: request.reason },
            },
          )
        : await getApiClient().POST(
            request.action === "approve"
              ? "/v1/projects/{projectId}/vectorPromotions/{vectorPromotionId}/approve"
              : "/v1/projects/{projectId}/vectorPromotions/{vectorPromotionId}/revoke-approval",
            options,
          );
    return response.status === HTTP_NO_CONTENT
      ? { success: true }
      : { status: response.status, success: false };
  } catch {
    // A lost response does not tell us whether the decision was persisted.
    return { success: false };
  }
};

export { executePromotionAction };
export type {
  PromotionAction,
  PromotionActionReference,
  PromotionActionRequest,
  PromotionActionResult,
};
