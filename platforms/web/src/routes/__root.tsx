import { createRootRoute, Outlet } from "@tanstack/react-router";

export const Route = createRootRoute({
  component: () => (
    <div className="min-h-screen bg-surface-canvas text-body-regular text-text-primary">
      <Outlet />
    </div>
  ),
});
