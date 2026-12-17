import { createFileRoute } from "@tanstack/react-router";
import { CreateOrganisationPage } from "../../features/organisations/create";

export const Route = createFileRoute("/admin/organisations/new")({
  component: CreateOrganisationPage,
});
