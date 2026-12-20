import { createFileRoute } from "@tanstack/react-router";
import { StepReview } from "../../features/applications/stepReview";

export const Route = createFileRoute("/$slug/projects/$project/applications/new/review")({
  component: StepReview,
});
