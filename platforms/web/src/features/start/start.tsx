import { Code } from "@connectrpc/connect";
import { useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { Navigate, useRouter } from "@tanstack/react-router";
import { AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { SetupPhase, SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { useEffect } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { Progress } from "../../ui/Progress";

// "/" has no page of its own (web spec §6). It leads to the setup, the login, or the list of
// organisations.
export function StartPage() {
  const { t } = useLingui();
  const router = useRouter();
  const state = useQuery(SetupService.method.getSetupState);
  // not_found is the answer of an installation that is set up (setup spec §6).
  const isSetUp = state.error?.code === Code.NotFound;
  const session = useQuery(AuthService.method.getSession, undefined, { enabled: isSetUp });
  const hasSession = session.data?.session !== undefined;
  const hasNoSession = session.error?.code === Code.Unauthenticated;

  useEffect(() => {
    if (hasSession) router.history.replace("/admin/organisations");
    else if (hasNoSession) router.history.replace("/login");
  }, [hasSession, hasNoSession, router]);

  if (state.data?.setupState?.phase === SetupPhase.REQUIRED) {
    return <Navigate to="/setup" replace />;
  }
  const failed = (state.error !== null && !isSetUp) || (session.error !== null && !hasNoSession);
  if (failed) {
    return (
      <EntryLayout>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button
          onPress={() =>
            void (state.error !== null && !isSetUp ? state.refetch() : session.refetch())
          }
        >
          {t`Try again`}
        </Button>
      </EntryLayout>
    );
  }
  return (
    <EntryLayout>
      <Progress label={t`Loading`} />
    </EntryLayout>
  );
}
