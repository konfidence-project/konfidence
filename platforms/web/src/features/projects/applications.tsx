import { useLingui } from "@lingui/react/macro";
import { EmptyState } from "../../ui/EmptyState";
import { Page } from "../../ui/Page";
import { useProjectCrumbs } from "./projects";

// The Applications page starts empty, without a button. M1 adds it (web spec §9e).
export function ApplicationsPage() {
  const { t } = useLingui();
  return (
    <Page title={t`Applications`} breadcrumbs={useProjectCrumbs(t`Applications`)} section="project">
      <EmptyState title={t`No applications`} />
    </Page>
  );
}
