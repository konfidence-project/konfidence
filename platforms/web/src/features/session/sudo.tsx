import { createConnectQueryKey, useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { useCallback, type ReactNode } from "react";
import type { SudoIndicatorProps } from "../../ui/SudoIndicator";
import { SudoProvider, type SudoProof } from "../../ui/sudo";

// The session carries `sudo_expire_time`, so every change of sudo mode ends in a read of it.
function useRefreshSession(): () => Promise<void> {
  const queryClient = useQueryClient();
  return useCallback(
    () =>
      queryClient.invalidateQueries({
        queryKey: createConnectQueryKey({
          schema: AuthService.method.getSession,
          cardinality: undefined,
        }),
      }),
    [queryClient],
  );
}

// Feeds BeginSudo and FinishSudo into the provider of ui/sudo.tsx, because components of ui/ never
// call the API (web spec §5, §9h).
export function SessionSudo(props: { children: ReactNode }) {
  const refreshSession = useRefreshSession();
  const { mutateAsync: beginSudo } = useMutation(AuthService.method.beginSudo);
  const { mutateAsync: finishSudo } = useMutation(AuthService.method.finishSudo);

  const begin = useCallback(async () => {
    const begun = await beginSudo({});
    return {
      requestOptionsJson: begun.requestOptionsJson,
      codeAllowed: begun.codeAllowed,
      challengeId: begun.challengeId,
    };
  }, [beginSudo]);

  const finish = useCallback(
    async (challengeId: string, proof: SudoProof) => {
      await finishSudo({
        challengeId,
        proof:
          proof.case === "passkey"
            ? { case: "responseJson", value: proof.value }
            : { case: "code", value: proof.value },
      });
      // The repeated call of the caller must find sudo mode, and the top bar must show it.
      await refreshSession();
    },
    [finishSudo, refreshSession],
  );

  return (
    <SudoProvider begin={begin} finish={finish}>
      {props.children}
    </SudoProvider>
  );
}

// The indicator of the top bar, for `sudo_expire_time`. It hides itself once that time passed. "End now" calls EndSudo.
export function useSudoIndicator(expireTime: Date | undefined): SudoIndicatorProps | undefined {
  const refreshSession = useRefreshSession();
  const { mutateAsync: endSudo } = useMutation(AuthService.method.endSudo);
  if (expireTime === undefined) return undefined;
  return {
    expireTime,
    onEnd: () => {
      // A failure leaves sudo mode as it is, and the read below shows the truth.
      void endSudo({})
        .catch(() => undefined)
        .then(refreshSession);
    },
  };
}
