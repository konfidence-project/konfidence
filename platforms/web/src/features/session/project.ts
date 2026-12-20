import { useParams } from "@tanstack/react-router";
import { useShell } from "../../ui/Page";
import { formatResourceSegment } from "../../ui/resourceSegment";
import { useCurrentProject } from "./session";

export function projectHref(slug: string, name: string, id: string, rest: string): string {
  return `/${slug}/projects/${formatResourceSegment(name, id)}/${rest}`;
}

// The breadcrumbs of a page of the current project (web spec §6). The organisation comes from the
// shell, so a page sends no request for it.
export function useProjectCrumbs(last: string) {
  const shell = useShell();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const { project } = useCurrentProject();
  const organisation = shell.organisations.find((candidate) => candidate.isCurrent)?.name ?? slug;
  return [
    { label: organisation, href: `/${slug}` },
    { label: project.name, href: projectHref(slug, project.name, project.id, "applications") },
    { label: last },
  ];
}
