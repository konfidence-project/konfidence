import { createFileRoute, redirect } from "@tanstack/react-router";

export const Route = createFileRoute("/account/")({
  beforeLoad: ({ search }) => {
    throw redirect({ to: "/account/overview", search, replace: true });
  },
});
