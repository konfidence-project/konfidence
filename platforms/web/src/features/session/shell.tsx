import { Code, ConnectError } from "@connectrpc/connect";
import {
  createConnectQueryKey,
  useInfiniteQuery,
  useMutation,
  useQuery,
} from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { Role, RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import {
  ProjectService,
  type ListProjectsResponse,
} from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { useEffect, useRef, useState } from "react";
import type { ProjectSwitcherProps } from "../../ui/ProjectSwitcher";
import { formatResourceSegment, parseResourceSegment } from "../../ui/resourceSegment";
import type { ShellContextValue } from "../../ui/Page";
import { Icon } from "../../ui/Icon";

const pageSize = 50;
// The filter of the core takes 512 bytes. A name has 100 characters of at most four bytes.
const maxSearchLength = 100;

export type Organisation = { id: string; name: string; slug: string };

// The texts of the shells. A `t` passed into a function returns empty strings, so one hook holds
// them all and the builders below receive the result.
export function useShellLabels() {
  const { t } = useLingui();
  return {
    projects: t`Projects`,
    settings: t`Settings`,
    loading: t`Loading`,
    failed: t`Something went wrong. Try again.`,
    tryAgain: t`Try again`,
    access: t`Access`,
    members: t`Members`,
    roles: t`Roles`,
    signIn: t`Sign-in`,
    security: t`Security`,
    general: t`General`,
    people: t`People`,
    repositories: t`Repositories and credentials`,
    values: t`Values`,
    registries: t`Registries`,
    bundleStore: t`Bundle store`,
    workloadIdentity: t`Workload identity`,
    backTo: (name: string) => t`Back to ${name}`,
  };
}
export type ShellLabels = ReturnType<typeof useShellLabels>;

// The segment of a project below `/<slug>/projects/`, or undefined outside a project (web spec §6).
export function projectSegmentOf(pathname: string): string | undefined {
  return /^\/[^/]+\/projects\/([^/]+)/.exec(pathname)?.[1];
}

export function projectIdOf(segment: string | undefined): string | undefined {
  return segment === undefined ? undefined : parseResourceSegment(segment, "prj");
}

// The filter of the project list for the text of the search field (project spec §6).
export function textFilter(search: string): string {
  const text = search.trim().slice(0, maxSearchLength);
  if (text === "") return "";
  return `text : "${text.replaceAll("\\", "\\\\").replaceAll('"', '\\"')}"`;
}

export function isNotFoundError(error: unknown): boolean {
  return error instanceof ConnectError && error.code === Code.NotFound;
}

const emptyNavigation = (labels: ShellLabels, settingsHref: string) => ({
  deliver: [],
  observe: [],
  insight: [],
  settings: { label: labels.settings, href: settingsHref },
});

// The shell of a member below `/<slug>`, or without an organisation when `organisation` is
// undefined. `project` is the project segment of the path, and `projectName` its name.
export function memberShell(
  labels: ShellLabels,
  input: {
    name: string;
    email?: string;
    pathname: string;
    onLogout: () => void;
    organisations: Organisation[];
    organisation?: Organisation;
    project?: { segment: string; name: string };
    // Only an Administrator gets "Organisation settings" (web spec §5c).
    administrator?: boolean;
  },
): ShellContextValue {
  const { organisation, project } = input;
  const base = organisation === undefined ? undefined : `/${organisation.slug}`;
  const projectBase =
    base === undefined || project === undefined ? undefined : `${base}/projects/${project.segment}`;
  const settings = (path: string) => `${base ?? ""}/settings/${path}`;
  const projectSettings = (path: string) => `${projectBase ?? ""}/settings/${path}`;

  return {
    person: { name: input.name, email: input.email },
    organisations: input.organisations.map((candidate) => ({
      name: candidate.name,
      href: `/${candidate.slug}`,
      isCurrent: candidate.slug === organisation?.slug,
    })),
    onLogout: input.onLogout,
    organisationSettingsHref:
      input.administrator === true && base !== undefined ? settings("members") : undefined,
    // The account page leads back to the organisation the person came from (web spec §5e).
    accountHref:
      organisation === undefined
        ? "/account/overview"
        : `/account/overview?from=${encodeURIComponent(organisation.slug)}`,
    currentHref: input.pathname,
    navigation: emptyNavigation(labels, base === undefined ? "/" : settings("members")),
    projectNavigation:
      projectBase === undefined
        ? undefined
        : {
            projectHrefs: {
              applications: `${projectBase}/applications`,
              fleetOverview: `${projectBase}/fleet/overview`,
              landscapes: `${projectBase}/fleet/landscapes`,
              landscapeGroups: `${projectBase}/fleet/landscape-groups`,
              metrics: `${projectBase}/insights/metrics`,
              audit: `${projectBase}/insights/audit`,
              settings: projectSettings("general"),
            },
          },
    settingsNavigation:
      projectBase !== undefined && project !== undefined
        ? {
            back: { label: labels.backTo(project.name), href: `${projectBase}/applications` },
            title: labels.settings,
            groups: [
              {
                entries: [
                  {
                    label: labels.general,
                    href: projectSettings("general"),
                    icon: <Icon name="sliders" />,
                  },
                  {
                    label: labels.people,
                    href: projectSettings("people"),
                    icon: <Icon name="people" />,
                  },
                  {
                    label: labels.repositories,
                    href: projectSettings("repositories"),
                    icon: <Icon name="branch" />,
                  },
                  {
                    label: labels.values,
                    href: projectSettings("values"),
                    icon: <Icon name="braces" />,
                  },
                  {
                    label: labels.registries,
                    href: projectSettings("registries"),
                    icon: <Icon name="box" />,
                  },
                  {
                    label: labels.bundleStore,
                    href: projectSettings("bundle-store"),
                    icon: <Icon name="archive" />,
                  },
                  {
                    label: labels.workloadIdentity,
                    href: projectSettings("workload-identity"),
                    icon: <Icon name="key" />,
                  },
                ],
              },
            ],
          }
        : {
            // The back link opens the landing project, which `/<slug>` finds (web spec §9i).
            back:
              organisation === undefined
                ? { label: labels.projects, href: "/" }
                : { label: labels.backTo(organisation.name), href: `/${organisation.slug}` },
            title: labels.settings,
            groups:
              organisation === undefined
                ? []
                : [
                    {
                      title: labels.access,
                      entries: [
                        {
                          label: labels.members,
                          href: settings("members"),
                          icon: <Icon name="people" />,
                        },
                        {
                          label: labels.roles,
                          href: settings("roles"),
                          icon: <Icon name="idCard" />,
                        },
                        {
                          label: labels.signIn,
                          href: settings("sign-in"),
                          icon: <Icon name="logIn" />,
                        },
                        {
                          label: labels.security,
                          href: settings("security"),
                          icon: <Icon name="shield" />,
                        },
                      ],
                    },
                  ],
          },
  };
}

// What the shell reads for an organisation, and for the project of the page (web spec §9g, §9i).
// These are its only calls: GetMyAccess, ListProjects, and for the project of the page GetProject
// and MarkProjectVisited.
export function useOrganisationScope(organisation: Organisation | undefined, projectId?: string) {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const organisationId = organisation?.id ?? "";
  const enabled = organisation !== undefined;
  const [search, setSearch] = useState("");
  const [createError, setCreateError] = useState<string>();
  // A retry of the same input keeps its request_id, so the core creates the project once.
  const attempt = useRef<{ input: string; requestId: string }>(undefined);

  const access = useQuery(RoleService.method.getMyAccess, { organisationId }, { enabled });
  const projectAccess = useQuery(
    RoleService.method.getMyAccess,
    { organisationId, projectId: projectId ?? "" },
    { enabled: enabled && projectId !== undefined },
  );

  const found = useInfiniteQuery(
    ProjectService.method.listProjects,
    { organisationId, pageSize, filter: textFilter(search), pageToken: "" },
    {
      enabled,
      pageParamKey: "pageToken" as const,
      getNextPageParam: (last: ListProjectsResponse) => last.nextPageToken || undefined,
    },
  );
  // The read answers the name, the etag, and the redirect of an old name, so every project page
  // waits for it (web spec §6).
  const read = useQuery(
    ProjectService.method.getProject,
    { organisationId, projectId: projectId ?? "" },
    { enabled: enabled && projectId !== undefined && projectAccess.isSuccess },
  );
  const current = read.data?.project;

  // The core keeps the last project of the person. One write per project of this session is enough.
  const markProjectVisited = useMutation(ProjectService.method.markProjectVisited);
  const marked = useRef<string>(undefined);
  const { mutate: mark } = markProjectVisited;
  useEffect(() => {
    if (current === undefined || marked.current === current.id) return;
    marked.current = current.id;
    mark({ organisationId, projectId: current.id });
  }, [current, organisationId, mark]);

  const createProject = useMutation(ProjectService.method.createProject);
  async function onCreate(input: { name: string; description: string }) {
    if (organisation === undefined) return;
    const key = JSON.stringify(input);
    if (attempt.current?.input !== key) {
      attempt.current = { input: key, requestId: crypto.randomUUID() };
    }
    setCreateError(undefined);
    try {
      const created = await createProject.mutateAsync({
        organisationId: organisation.id,
        project: { name: input.name, description: input.description },
        requestId: attempt.current.requestId,
      });
      attempt.current = undefined;
      await queryClient.invalidateQueries({
        queryKey: createConnectQueryKey({
          schema: ProjectService.method.listProjects,
          cardinality: undefined,
        }),
      });
      const project = created.project;
      if (project !== undefined) {
        const segment = formatResourceSegment(project.name, project.id);
        router.history.push(`/${organisation.slug}/projects/${segment}/applications`);
      }
    } catch (err) {
      setCreateError(t`The project was not created. Try again.`);
      throw err;
    }
  }

  const slug = organisation?.slug ?? "";
  const switcher: ProjectSwitcherProps | undefined = enabled
    ? {
        current: current === undefined ? undefined : { name: current.name },
        projects: (found.data?.pages.flatMap((page) => page.projects) ?? []).map((project) => ({
          id: project.id,
          name: project.name,
          description: project.description,
          href: `/${slug}/projects/${formatResourceSegment(project.name, project.id)}/applications`,
        })),
        search,
        onSearchChange: setSearch,
        isLoading: found.isFetching,
        onLoadMore: found.hasNextPage ? () => void found.fetchNextPage() : undefined,
        canCreate: access.data?.permissions.includes("project.create") ?? false,
        onCreate,
        createError,
      }
    : undefined;

  return {
    access,
    projectAccess,
    project: current,
    projectRead: read,
    switcher,
    // The organisation role decides "Organisation settings" in the user menu (web spec §5c). Only
    // an Administrator holds `role.bind` on the organisation (access spec §6).
    administrator:
      access.data?.organisationRole === Role.ADMINISTRATOR ||
      (access.data?.permissions.includes("role.bind") ?? false),
  };
}
