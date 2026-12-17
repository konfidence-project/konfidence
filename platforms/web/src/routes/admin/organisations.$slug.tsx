import { createFileRoute } from "@tanstack/react-router";
import { OrganisationPage } from "../../features/organisations/organisation";

export const Route = createFileRoute("/admin/organisations/$slug")({
  component: OrganisationPage,
});
