import { createFileRoute } from "@tanstack/react-router";
import { PeoplePage } from "../../features/members/people";

export const Route = createFileRoute("/$slug/projects/$project/settings/people")({
  component: PeoplePage,
});
