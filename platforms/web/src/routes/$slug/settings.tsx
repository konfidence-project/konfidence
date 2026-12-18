import { createFileRoute } from "@tanstack/react-router";
import { SettingsPage } from "../../features/settings/settings";

export const Route = createFileRoute("/$slug/settings")({
  component: SettingsPage,
});
