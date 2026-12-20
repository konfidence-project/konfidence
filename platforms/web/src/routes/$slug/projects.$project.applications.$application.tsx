import { createFileRoute, Outlet } from "@tanstack/react-router";

export const Route = createFileRoute("/$slug/projects/$project/applications/$application")({
  component: Outlet,
});
