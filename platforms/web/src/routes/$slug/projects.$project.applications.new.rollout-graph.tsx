import { createFileRoute } from "@tanstack/react-router";
import { StepGraph } from "../../features/applications/stepGraph";

export const Route = createFileRoute("/$slug/projects/$project/applications/new/rollout-graph")({
  component: StepGraph,
});
