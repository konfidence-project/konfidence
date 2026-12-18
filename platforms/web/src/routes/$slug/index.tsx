import { createFileRoute } from "@tanstack/react-router";
import { ProjectsPage } from "../../features/projects/projects";

export const Route = createFileRoute("/$slug/")({
  component: ProjectsPage,
});
