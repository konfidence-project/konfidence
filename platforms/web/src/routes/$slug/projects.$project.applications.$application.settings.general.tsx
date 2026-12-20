import { createFileRoute } from "@tanstack/react-router";
import { SettingsGeneralPage } from "../../features/applications/settingsGeneral";

export const Route = createFileRoute(
  "/$slug/projects/$project/applications/$application/settings/general",
)({
  component: SettingsGeneralPage,
});
