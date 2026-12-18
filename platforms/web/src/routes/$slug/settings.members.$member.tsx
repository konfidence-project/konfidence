import { createFileRoute } from "@tanstack/react-router";
import { MemberPage } from "../../features/members/member";

export const Route = createFileRoute("/$slug/settings/members/$member")({
  component: MemberPage,
});
