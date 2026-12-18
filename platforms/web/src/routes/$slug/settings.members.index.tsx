import { createFileRoute } from "@tanstack/react-router";
import { MembersPage } from "../../features/members/members";

export const Route = createFileRoute("/$slug/settings/members/")({
  component: MembersPage,
});
