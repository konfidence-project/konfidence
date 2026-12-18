import { createFileRoute } from "@tanstack/react-router";
import { SecurityPage } from "../../features/settings/settings";

export const Route = createFileRoute("/$slug/settings/security")({
  component: SecurityPage,
});
