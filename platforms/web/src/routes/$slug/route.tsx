import { createFileRoute } from "@tanstack/react-router";
import { OrganisationGuard } from "../../features/session/session";

export const Route = createFileRoute("/$slug")({
  component: OrganisationGuard,
});
