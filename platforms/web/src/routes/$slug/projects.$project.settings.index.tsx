import { createFileRoute, redirect } from "@tanstack/react-router";

export const Route = createFileRoute("/$slug/projects/$project/settings/")({
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/$slug/projects/$project/settings/general", params, replace: true });
  },
});
