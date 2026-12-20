import { createFileRoute, redirect } from "@tanstack/react-router";

export const Route = createFileRoute(
  "/$slug/projects/$project/applications/$application/settings/",
)({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: "/$slug/projects/$project/applications/$application/settings/general",
      params,
      replace: true,
    });
  },
});
