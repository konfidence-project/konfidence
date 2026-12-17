import { createRootRoute, Outlet, useRouter } from "@tanstack/react-router";
import { RouterProvider as AriaRouterProvider } from "react-aria-components";

function Root() {
  const router = useRouter();
  // Without this, a React Aria Link with an href reloads the page.
  return (
    <AriaRouterProvider navigate={(to) => void router.navigate({ to })} useHref={(href) => href}>
      <div className="min-h-screen bg-surface-canvas text-body-regular text-text-primary">
        <Outlet />
      </div>
    </AriaRouterProvider>
  );
}

export const Route = createRootRoute({ component: Root });
