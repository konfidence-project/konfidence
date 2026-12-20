import { createFileRoute } from "@tanstack/react-router";
import { OverviewPage } from "../../features/applications/overview";

export const Route = createFileRoute("/$slug/projects/$project/applications/$application/")({
  component: OverviewPage,
});
