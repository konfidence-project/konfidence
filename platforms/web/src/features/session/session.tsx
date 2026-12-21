import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { Outlet, useLocation, useParams, useRouter } from "@tanstack/react-router";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import type { Project } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { createContext, useContext, useEffect, useRef, type ReactNode } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { AppShell } from "../../ui/AppShell";
import { EntryLayout } from "../../ui/EntryLayout";
import { Icon } from "../../ui/Icon";
import { MissingPage, type MissingKind } from "../../ui/MissingPage";
import { ShellProvider, type ShellContextValue } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { formatResourceSegment } from "../../ui/resourceSegment";
import {
  memberShell,
  isNotFoundError,
  projectIdOf,
  projectSegmentOf,
  useOrganisationScope,
  useShellLabels,
  type ShellLabels,
} from "./shell";
import { SessionSudo, useSudoIndicator } from "./sudo";

function isUnauthenticated(error: unknown): boolean {
  return error instanceof ConnectError && error.code === Code.Unauthenticated;
}

type Person = { name: string; email: string; kind: AccountKind };

type Resolved =
  | { node: ReactNode }
  | {
      person: Person;
      member: boolean;
      pathname: string;
      // The end of sudo mode, empty outside it (web spec §9h).
      sudoExpire: Date | undefined;
      onLogout: () => void;
    };

// What the guards share (web spec §9d): the session, the login redirect on a lost session, and the
// logout. A guard shows `node` while the person is not ready, and builds its shell from the rest.
function useSessionState(): Resolved {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const pathname = useLocation({ select: (location) => location.pathname });
  const session = useQuery(AuthService.method.getSession);
  const logout = useMutation(AuthService.method.logout);
  // A logout clears the cache. The refetches that follow must not send the person to the login
  // again with a return path.
  const leaving = useRef(false);

  useEffect(() => {
    function openLogin() {
      if (leaving.current) return;
      leaving.current = true;
      // The fragment stays out of the return path, because it may carry a token.
      const { pathname, searchStr } = router.state.location;
      // The login page sends a person with a cached session straight back, so the ended one must go.
      queryClient.removeQueries();
      router.history.replace(`/login?return=${encodeURIComponent(pathname + searchStr)}`);
    }
    if (isUnauthenticated(session.error)) openLogin();
    const stopQueries = queryClient.getQueryCache().subscribe((event) => {
      if (event.type === "updated" && event.action.type === "error") {
        if (isUnauthenticated(event.query.state.error)) openLogin();
      }
    });
    // A failed mutation reports only to the mutation cache.
    const stopMutations = queryClient.getMutationCache().subscribe((event) => {
      if (event.type === "updated" && event.action.type === "error") {
        if (isUnauthenticated(event.mutation.state.error)) openLogin();
      }
    });
    return () => {
      stopQueries();
      stopMutations();
    };
  }, [queryClient, router, session.error]);

  async function endSession() {
    leaving.current = true;
    try {
      await logout.mutateAsync({});
    } catch {
      // The person leaves in either case. The login shows whether the session is still alive.
    }
    router.history.replace("/login");
    queryClient.clear();
  }

  if (session.isPending || isUnauthenticated(session.error)) {
    return {
      node: (
        <EntryLayout>
          <Progress label={t`Loading`} />
        </EntryLayout>
      ),
    };
  }
  const person = session.data?.session;
  if (session.error !== null || person === undefined) {
    return {
      node: (
        <EntryLayout>
          <Alert>{t`Something went wrong. Try again.`}</Alert>
          <Button onPress={() => void session.refetch()}>{t`Try again`}</Button>
        </EntryLayout>
      ),
    };
  }
  return {
    person: { name: person.name, email: person.email, kind: person.accountKind },
    member: person.accountKind === AccountKind.MEMBER,
    pathname,
    sudoExpire:
      person.sudoExpireTime === undefined ? undefined : timestampDate(person.sudoExpireTime),
    onLogout: () => void endSession(),
  };
}

// The pages below a guard find its shell here, because the missing page needs the frame without the
// title that Page adds, and a full screen needs the top bar.
type GuardContextValue = {
  shell: ShellContextValue;
  missing: MissingKind;
  breadcrumbs: { label: string; href?: string }[];
  go: string;
  // The project of the page, set below a project (web spec §9e).
  project?: { project: Project; refetch: () => Promise<unknown>; permissions: string[] };
};

const GuardContext = createContext<GuardContextValue | undefined>(undefined);

// The shell of the guard above. A full screen (web spec §5b) takes its top bar and person from it.
export function useGuardShell(): ShellContextValue {
  const guard = useContext(GuardContext);
  if (!guard) throw new Error("useGuardShell needs a guard above it");
  return guard.shell;
}

// The project of the page with its etag, and a read that refreshes both. Only pages below a
// project may call it.
export function useCurrentProject(): { project: Project; refetch: () => Promise<unknown> } {
  const current = useContext(GuardContext)?.project;
  if (!current) throw new Error("useCurrentProject needs a project guard above it");
  return { project: current.project, refetch: current.refetch };
}

// The permissions of the person on the project of the page, from GetMyAccess. Only pages below a
// project may call it.
export function useProjectPermissions(): string[] {
  const current = useContext(GuardContext)?.project;
  if (!current) throw new Error("useProjectPermissions needs a project guard above it");
  return current.permissions;
}

// The page of a path below a guard that no route claims. The catch-all routes render it (web spec §6).
export function MissingRoute() {
  const guard = useContext(GuardContext);
  if (!guard) throw new Error("MissingRoute needs a guard above it");
  return <MissingInShell {...guard} />;
}

function MissingInShell(props: GuardContextValue) {
  const router = useRouter();
  const { shell } = props;
  return (
    <AppShell
      navigation={shell.navigation}
      currentHref={shell.currentHref}
      breadcrumbs={props.breadcrumbs}
      topBar={shell.topBar}
      person={shell.person}
      organisations={shell.organisations}
      onLogout={shell.onLogout}
      organisationSettingsHref={shell.organisationSettingsHref}
      accountHref={shell.accountHref}
    >
      <MissingPage {...props.missing} onGo={() => router.history.push(props.go)} />
    </AppShell>
  );
}

function Guarded(props: { value: GuardContextValue; missingNow: boolean }) {
  return (
    <SessionSudo>
      <GuardContext.Provider value={props.value}>
        <ShellProvider value={props.value.shell}>
          {props.missingNow ? (
            <MissingInShell {...props.value} />
          ) : (
            // A page of one project never keeps its state, or the data it holds, for another.
            <Outlet key={props.value.project?.project.id} />
          )}
        </ShellProvider>
      </GuardContext.Provider>
    </SessionSudo>
  );
}

type Waiting = { isPending: boolean; error: ConnectError | null; refetch: () => unknown };

// The screen of a guard that waits for a read, or that cannot show its page without it.
function waitingFor(reads: Waiting[], labels: ShellLabels) {
  if (reads.some((read) => read.isPending)) {
    return (
      <EntryLayout>
        <Progress label={labels.loading} />
      </EntryLayout>
    );
  }
  const failed = reads.find((read) => read.error !== null);
  if (failed) {
    // An ended session sends the person to the login through the effect of the session.
    return (
      <EntryLayout>
        <Alert>{labels.failed}</Alert>
        <Button onPress={() => void failed.refetch()}>{labels.tryAgain}</Button>
      </EntryLayout>
    );
  }
  return undefined;
}

// A read that never started stays pending, and must not hold the guard.
function ifEnabled(enabled: boolean, read: Waiting): Waiting {
  return enabled ? read : { isPending: false, error: null, refetch: () => undefined };
}

// The guard of /admin (web spec §6). A superadmin sees the installation. A member sees the page
// that does not exist, which names no detail.
export function AdminGuard() {
  return <SessionShellGuard account={false} />;
}

// The guard of /account (web spec §5e): every person who is logged in reaches their account settings.
export function AccountGuard() {
  return <SessionShellGuard account />;
}

function SessionShellGuard(props: { account: boolean }) {
  const { t } = useLingui();
  const labels = useShellLabels();
  const state = useSessionState();
  const mine = useQuery(MemberService.method.listMyOrganisations, undefined, {
    enabled: "person" in state && state.member,
  });
  const sudo = useSudoIndicator("person" in state ? state.sudoExpire : undefined);
  if ("node" in state) return state.node;
  const { person, pathname, onLogout } = state;

  if (!state.member) {
    const shell: ShellContextValue = {
      person: { name: person.name, email: person.email },
      // A superadmin belongs to no organisation.
      organisations: [],
      onLogout,
      accountHref: "/account/overview",
      currentHref: pathname,
      topBar: { sudo },
      navigation: {
        installation: [
          {
            label: t`Organisations`,
            href: "/admin/organisations",
            icon: <Icon name="organisations" />,
          },
        ],
        deliver: [],
        observe: [],
        insight: [],
        settings: {
          label: t`Settings`,
          href: "/admin/settings",
          icon: <Icon name="settings" />,
        },
      },
      settingsNavigation: {
        back: { label: t`Organisations`, href: "/admin/organisations" },
        title: t`Settings`,
        groups: [
          {
            title: t`Installation`,
            entries: [
              {
                label: t`Superadmins`,
                href: "/admin/settings/superadmins",
                icon: <Icon name="people" />,
              },
            ],
          },
        ],
      },
    };
    return (
      <Guarded
        missingNow={false}
        value={{
          shell,
          missing: { kind: "superadmin" },
          breadcrumbs: [],
          go: "/admin/organisations",
        }}
      />
    );
  }

  const waiting = waitingFor([mine], labels);
  if (waiting) return waiting;
  const shell = memberShell(labels, {
    name: person.name,
    email: person.email,
    pathname,
    onLogout,
    organisations: mine.data?.organisations ?? [],
  });
  return (
    <Guarded
      missingNow={!props.account}
      value={{
        shell: { ...shell, topBar: { sudo } },
        missing: { kind: "member-outside" },
        breadcrumbs: [],
        go: "/",
      }}
    />
  );
}

// The guard of /<slug> (web spec §9d). It finds the organisation in ListMyOrganisations. An
// unknown slug and the slug of another organisation look alike, and a superadmin has no
// organisation at all.
export function OrganisationGuard() {
  const { t } = useLingui();
  const labels = useShellLabels();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const state = useSessionState();
  const isMember = "person" in state && state.member;
  const mine = useQuery(MemberService.method.listMyOrganisations, undefined, {
    enabled: isMember,
  });
  const organisation = mine.data?.organisations.find((candidate) => candidate.slug === slug);
  const segment = "person" in state ? projectSegmentOf(state.pathname) : undefined;
  const projectId = projectIdOf(segment);
  const scope = useOrganisationScope(organisation, projectId);
  const sudo = useSudoIndicator("person" in state ? state.sudoExpire : undefined);
  const router = useRouter();
  // An old name moves to the current segment, and only after GetProject answered (web spec §6).
  const currentSegment =
    scope.project === undefined
      ? undefined
      : formatResourceSegment(scope.project.name, scope.project.id);
  useEffect(() => {
    if (segment === undefined || currentSegment === undefined || segment === currentSegment) return;
    const { pathname, searchStr } = router.state.location;
    router.history.replace(
      pathname.replace(`/projects/${segment}`, `/projects/${currentSegment}`) + searchStr,
    );
  }, [segment, currentSegment, router]);
  if ("node" in state) return state.node;
  const { person, pathname, onLogout } = state;

  if (!state.member) {
    const shell: ShellContextValue = {
      person: { name: person.name, email: person.email },
      organisations: [],
      onLogout,
      accountHref: "/account/overview",
      currentHref: pathname,
      topBar: { sudo },
      navigation: {
        installation: [
          {
            label: t`Organisations`,
            href: "/admin/organisations",
            icon: <Icon name="organisations" />,
          },
        ],
        deliver: [],
        observe: [],
        insight: [],
        settings: {
          label: t`Settings`,
          href: "/admin/settings",
          icon: <Icon name="settings" />,
        },
      },
      settingsNavigation: {
        back: { label: t`Organisations`, href: "/admin/organisations" },
        title: t`Settings`,
        groups: [],
      },
    };
    return (
      <Guarded
        missingNow
        value={{
          shell,
          missing: { kind: "superadmin" },
          breadcrumbs: [],
          go: "/admin/organisations",
        }}
      />
    );
  }

  const waiting = waitingFor([mine], labels);
  if (waiting) return waiting;
  const organisations = mine.data?.organisations ?? [];
  if (organisation === undefined) {
    const shell = memberShell(labels, {
      name: person.name,
      email: person.email,
      pathname,
      onLogout,
      organisations,
    });
    return (
      <Guarded
        missingNow
        value={{
          shell: { ...shell, topBar: { sudo } },
          missing: { kind: "member-outside" },
          breadcrumbs: [],
          go: "/",
        }}
      />
    );
  }

  const inProject = segment !== undefined;
  const projectUnknown =
    inProject && (projectId === undefined || isNotFoundError(scope.projectAccess.error));
  const waitingScope = waitingFor(
    [
      scope.access,
      ...(inProject && !projectUnknown
        ? [scope.projectAccess, ifEnabled(scope.projectAccess.isSuccess, scope.projectRead)]
        : []),
    ],
    labels,
  );
  if (waitingScope) return waitingScope;

  const projectMissing = inProject && (projectUnknown || isNotFoundError(scope.projectRead.error));
  const project =
    inProject && scope.project !== undefined ? { segment, name: scope.project.name } : undefined;
  const base = memberShell(labels, {
    name: person.name,
    email: person.email,
    pathname,
    onLogout,
    organisations,
    organisation,
    project,
    administrator: scope.administrator,
  });
  const shell: ShellContextValue = {
    ...base,
    topBar: {
      logoHref: `/${slug}`,
      switcher: scope.switcher,
      sudo,
    },
  };
  return (
    <Guarded
      missingNow={projectMissing}
      value={{
        shell,
        missing: { kind: "member-inside", organisation: organisation.name },
        breadcrumbs: [{ label: organisation.name, href: `/${slug}` }, { label: t`Projects` }],
        go: `/${slug}`,
        project:
          scope.project === undefined
            ? undefined
            : {
                project: scope.project,
                refetch: () => scope.projectRead.refetch(),
                permissions: scope.projectAccess.data?.permissions ?? [],
              },
      }}
    />
  );
}

// The guard of every page after login in the first slice. The route of /admin used it before the
// guards were split.
export const SessionGuard = AdminGuard;
