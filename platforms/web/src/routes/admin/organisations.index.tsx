import { createFileRoute } from "@tanstack/react-router";
import { OrganisationsPage } from "../../features/organisations/organisations";

export const Route = createFileRoute("/admin/organisations/")({
  component: OrganisationsPage,
});
