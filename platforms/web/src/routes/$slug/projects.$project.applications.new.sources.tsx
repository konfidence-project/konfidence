import { createFileRoute } from "@tanstack/react-router";
import { StepSources } from "../../features/applications/stepSources";

export const Route = createFileRoute("/$slug/projects/$project/applications/new/sources")({
  component: StepSources,
});
