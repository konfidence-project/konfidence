import { createFileRoute, redirect } from "@tanstack/react-router";

export const Route = createFileRoute("/$slug/projects/$project/")({
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/$slug/projects/$project/applications", params, replace: true });
  },
});
