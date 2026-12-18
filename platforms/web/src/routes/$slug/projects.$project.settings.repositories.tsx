import { createFileRoute } from "@tanstack/react-router";
import { useLingui } from "@lingui/react/macro";
import { InactivePage } from "../../features/projects/inactive";

function Page() {
  const { t } = useLingui();
  return <InactivePage title={t`Repositories and credentials`} />;
}

export const Route = createFileRoute("/$slug/projects/$project/settings/repositories")({
  component: Page,
});
