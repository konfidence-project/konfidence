import { Code } from "@connectrpc/connect";
import { useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { createFileRoute, Navigate } from "@tanstack/react-router";
import { SetupPhase, SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { Alert } from "../ui/Alert";
import { Button } from "../ui/Button";

export const Route = createFileRoute("/")({
  component: StartPage,
});

function StartPage() {
  const { t } = useLingui();
  const state = useQuery(SetupService.method.getSetupState);

  if (state.isPending) {
    return (
      <main className="mx-auto max-w-md p-8">
        <progress className="w-full" aria-label={t`Loading`} />
      </main>
    );
  }
  if (state.data?.setupState?.phase === SetupPhase.REQUIRED) {
    return <Navigate to="/setup" replace />;
  }
  // not_found is the answer of an installation that is set up (setup spec §6).
  if (state.error !== null && state.error.code !== Code.NotFound) {
    return (
      <main className="mx-auto max-w-md space-y-4 p-8">
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void state.refetch()}>{t`Try again`}</Button>
      </main>
    );
  }
  return (
    <main className="mx-auto max-w-md p-8">
      <h1 className="text-2xl font-semibold">{t`Konfidence`}</h1>
    </main>
  );
}
