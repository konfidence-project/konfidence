import { createFileRoute } from "@tanstack/react-router";
import { SettingsSourcesPage } from "../../features/applications/settingsSources";

export const Route = createFileRoute(
  "/$slug/projects/$project/applications/$application/settings/sources",
)({
  component: SettingsSourcesPage,
});
