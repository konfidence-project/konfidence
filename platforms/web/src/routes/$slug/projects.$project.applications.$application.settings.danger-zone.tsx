import { createFileRoute } from "@tanstack/react-router";
import { useLingui } from "@lingui/react/macro";
import { InactiveSettingsPage } from "../../features/applications/settingsShell";

function Page() {
  const { t } = useLingui();
  return <InactiveSettingsPage title={t`Danger zone`} />;
}

export const Route = createFileRoute(
  "/$slug/projects/$project/applications/$application/settings/danger-zone",
)({
  component: Page,
});
