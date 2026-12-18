import { createFileRoute } from "@tanstack/react-router";
import { GeneralPage } from "../../features/projects/general";

export const Route = createFileRoute("/$slug/projects/$project/settings/general")({
  component: GeneralPage,
});
