import { createFileRoute } from "@tanstack/react-router";
import { StepLandscapes } from "../../features/applications/stepLandscapes";

export const Route = createFileRoute("/$slug/projects/$project/applications/new/landscapes")({
  component: StepLandscapes,
});
