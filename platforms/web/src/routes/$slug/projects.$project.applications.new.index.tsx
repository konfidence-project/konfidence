import { createFileRoute } from "@tanstack/react-router";

// The provider of the wizard leads this path to the reached step.
export const Route = createFileRoute("/$slug/projects/$project/applications/new/")({
  component: () => null,
});
