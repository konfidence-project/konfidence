import { useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useLocation, useParams, useRouter } from "@tanstack/react-router";
import {
  ApplicationService,
  type Application,
} from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { createContext, useContext, useEffect, type ReactNode } from "react";
import { Alert } from "../../ui/Alert";
import { EmptyCanvas } from "../../ui/EmptyCanvas";
import { Icon } from "../../ui/Icon";
import { useShell } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { formatResourceSegment, parseResourceSegment } from "../../ui/resourceSegment";
import { SettingsLayout } from "../../ui/SettingsLayout";
import { isNotFound } from "../../ui/apiError";
import { projectHref, useProjectCrumbs } from "../session/project";
import { MissingRoute, useCurrentProject, useProjectPermissions } from "../session/session";

type Loaded = {
  application: Application;
  refetch: () => Promise<unknown>;
  // The overview of the application, with its current segment.
  href: string;
};

const ApplicationContext = createContext<Loaded | undefined>(undefined);

export function useApplication(): Loaded {
  const loaded = useContext(ApplicationContext);
  if (!loaded) throw new Error("useApplication needs an ApplicationLoader above it");
  return loaded;
}

const segmentOf = /\/applications\/([^/]+)/;

// Reads the application of the address (web spec §6). An unknown or unreadable segment and a
// `not_found` answer show the page that does not exist.
export function ApplicationLoader(props: { children: ReactNode }) {
  const { t } = useLingui();
  const router = useRouter();
  const { project } = useCurrentProject();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const pathname = useLocation({ select: (location) => location.pathname });
  const segment = segmentOf.exec(pathname)?.[1];
  const id = segment === undefined ? undefined : parseResourceSegment(segment, "app");
  const query = useQuery(
    ApplicationService.method.getApplication,
    { organisationId: project.organisationId, projectId: project.id, applicationId: id ?? "" },
    { enabled: id !== undefined },
  );
  const application = query.data?.application;
  const current =
    application === undefined ? undefined : formatResourceSegment(application.name, application.id);

  // An old name, and the name after a rename, move to the current segment.
  useEffect(() => {
    if (segment === undefined || current === undefined || segment === current) return;
    const { pathname: now, searchStr } = router.state.location;
    router.history.replace(
      now.replace(`/applications/${segment}`, `/applications/${current}`) + searchStr,
    );
  }, [segment, current, router]);

  if (id === undefined) return <MissingRoute />;
  if (query.error !== null) {
    if (isNotFound(query.error)) return <MissingRoute />;
    return <Alert>{t`Something went wrong. Try again.`}</Alert>;
  }
  if (application === undefined || current === undefined) {
    return <Progress label={t`Loading`} />;
  }
  return (
    <ApplicationContext.Provider
      value={{
        application,
        refetch: query.refetch,
        href: projectHref(slug, project.name, project.id, `applications/${current}`),
      }}
    >
      {props.children}
    </ApplicationContext.Provider>
  );
}

function Frame(props: { title: string; children: ReactNode }) {
  const { t } = useLingui();
  const shell = useShell();
  const { application, href } = useApplication();
  const projectCrumbs = useProjectCrumbs(t`Applications`);
  const base = `${href}/settings`;
  const entry = (label: string, path: string, icon: Parameters<typeof Icon>[0]["name"]) => ({
    label,
    href: `${base}/${path}`,
    icon: <Icon name={icon} />,
  });
  return (
    <SettingsLayout
      person={shell.person}
      organisations={shell.organisations}
      onLogout={shell.onLogout}
      organisationSettingsHref={shell.organisationSettingsHref}
      accountHref={shell.accountHref}
      topBar={shell.topBar}
      currentHref={shell.currentHref}
      breadcrumbs={[
        ...projectCrumbs.slice(0, 2),
        { label: t`Applications`, href: projectCrumbs[1]?.href },
        { label: application.name },
        { label: props.title },
      ]}
      settings={{
        back: { label: application.name, href },
        title: t`Settings`,
        groups: [
          {
            title: t`Application`,
            entries: [
              entry(t`General`, "general", "settings"),
              entry(t`Sources`, "sources", "branch"),
              entry(t`Values`, "values", "braces"),
            ],
          },
          {
            title: t`Delivery`,
            entries: [
              entry(t`Landscapes`, "landscapes", "server"),
              entry(t`Rings`, "rings", "share"),
              entry(t`Rollout rules`, "rollout-rules", "approve"),
            ],
          },
          {
            title: t`Access`,
            entries: [
              entry(t`People and roles`, "people", "people"),
              entry(t`Danger zone`, "danger-zone", "archive"),
            ],
          },
        ],
      }}
    >
      <div className="flex flex-col gap-3">
        <h1 className="text-heading-h1 text-text-primary">{props.title}</h1>
        {props.children}
      </div>
    </SettingsLayout>
  );
}

// The frame of every settings page of an application: back link, title, and sections (web spec
// §5e, §9n). It needs `application.edit` on the project; without it the page does not exist.
export function SettingsShell(props: { title: string; children: ReactNode }) {
  const permissions = useProjectPermissions();
  if (!permissions.includes("application.edit")) return <MissingRoute />;
  return (
    <ApplicationLoader>
      <Frame title={props.title}>{props.children}</Frame>
    </ApplicationLoader>
  );
}

// A settings page without its slice (web spec §9i).
export function InactiveSettingsPage(props: { title: string }) {
  return (
    <SettingsShell title={props.title}>
      <EmptyCanvas />
    </SettingsShell>
  );
}
