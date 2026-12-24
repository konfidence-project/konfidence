import { createFileRoute } from "@tanstack/react-router";
import { LandscapesPage } from "../../features/landscapes/landscapes";

export const Route = createFileRoute("/$slug/projects/$project/fleet/landscapes")({
  component: LandscapesPage,
});
