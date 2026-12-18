import { createFileRoute } from "@tanstack/react-router";
import { RolesPage } from "../../features/members/roles";

export const Route = createFileRoute("/$slug/settings/roles")({
  component: RolesPage,
});
