import { createFileRoute } from "@tanstack/react-router";
import { StepApplication } from "../../features/applications/stepApplication";

export const Route = createFileRoute("/$slug/projects/$project/applications/new/application")({
  component: StepApplication,
});
