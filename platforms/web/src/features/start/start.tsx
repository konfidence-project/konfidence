import { Code } from "@connectrpc/connect";
import { useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { Navigate } from "@tanstack/react-router";
import { SetupPhase, SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { Progress } from "../../ui/Progress";

export function StartPage() {
  const { t } = useLingui();
  const state = useQuery(SetupService.method.getSetupState);

  if (state.isPending) {
    return (
      <EntryLayout>
        <Progress label={t`Loading`} />
      </EntryLayout>
    );
  }
  if (state.data?.setupState?.phase === SetupPhase.REQUIRED) {
    return <Navigate to="/setup" replace />;
  }
  // not_found is the answer of an installation that is set up (setup spec §6).
  if (state.error !== null && state.error.code !== Code.NotFound) {
    return (
      <EntryLayout>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void state.refetch()}>{t`Try again`}</Button>
      </EntryLayout>
    );
  }
  return <EntryLayout title={t`Konfidence`} />;
}
