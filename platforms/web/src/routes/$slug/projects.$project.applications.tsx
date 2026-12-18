import { createFileRoute } from "@tanstack/react-router";
import { ApplicationsPage } from "../../features/projects/applications";

export const Route = createFileRoute("/$slug/projects/$project/applications")({
  component: ApplicationsPage,
});
