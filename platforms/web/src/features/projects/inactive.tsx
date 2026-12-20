import { EmptyCanvas } from "../../ui/EmptyCanvas";
import { Page, useShell } from "../../ui/Page";
import { useProjectCrumbs } from "../session/project";

// An inactive page shows an empty canvas and sends no request (web spec §9i). The settings of a
// project keep the settings layout.
export function InactivePage(props: { title: string }) {
  const shell = useShell();
  const inSettings = shell.currentHref.includes("/settings/");
  return (
    <Page
      title={props.title}
      breadcrumbs={useProjectCrumbs(props.title)}
      section={inSettings ? "settings" : "project"}
    >
      <EmptyCanvas />
    </Page>
  );
}
