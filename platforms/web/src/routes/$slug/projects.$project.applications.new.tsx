import { createFileRoute, Outlet, useLocation } from "@tanstack/react-router";
import { WizardProvider } from "../../features/applications/wizard";

// The router can render the old matches for one more pass after the address left the wizard. The
// provider would then lead the person back to the reached step, so it mounts only under `/new`.
function Wizard() {
  const inWizard = useLocation({
    select: (location) => /\/applications\/new(\/|$)/.test(location.pathname),
  });
  if (!inWizard) return null;
  return (
    <WizardProvider>
      <Outlet />
    </WizardProvider>
  );
}

export const Route = createFileRoute("/$slug/projects/$project/applications/new")({
  component: Wizard,
});
