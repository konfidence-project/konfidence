import { Code, ConnectError } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient, type UseQueryResult } from "@tanstack/react-query";
import { Outlet, useLocation, useParams, useRouter } from "@tanstack/react-router";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import {
  type ListMyOrganisationsResponse,
  MemberService,
} from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { createContext, useContext, useEffect, useRef, type ReactNode } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { AppShell } from "../../ui/AppShell";
import { EntryLayout } from "../../ui/EntryLayout";
import { NavIcon } from "../../ui/NavIcon";
import { MissingPage, type MissingKind } from "../../ui/MissingPage";
import { ShellProvider, type ShellContextValue } from "../../ui/Page";
import { Progress } from "../../ui/Progress";

function isUnauthenticated(error: unknown): boolean {
  return error instanceof ConnectError && error.code === Code.Unauthenticated;
}

type Person = { name: string; kind: AccountKind };

type Resolved =
  { node: ReactNode } | { person: Person; member: boolean; pathname: string; onLogout: () => void };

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
    person: { name: person.name, kind: person.accountKind },
    member: person.accountKind === AccountKind.MEMBER,
    pathname,
    onLogout: () => void endSession(),
  };
}

// The pages below a guard find its shell here, because the missing page needs the frame without the
// title that Page adds.
type GuardContextValue = {
  shell: ShellContextValue;
  missing: MissingKind;
  breadcrumbs: { label: string; href?: string }[];
  go: string;
};

const GuardContext = createContext<GuardContextValue | undefined>(undefined);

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
      person={shell.person}
      organisations={shell.organisations}
      onLogout={shell.onLogout}
    >
      <MissingPage {...props.missing} onGo={() => router.history.push(props.go)} />
    </AppShell>
  );
}

function Guarded(props: { value: GuardContextValue; missingNow: boolean }) {
  return (
    <GuardContext.Provider value={props.value}>
      <ShellProvider value={props.value.shell}>
        {props.missingNow ? <MissingInShell {...props.value} /> : <Outlet />}
      </ShellProvider>
    </GuardContext.Provider>
  );
}

// The Lingui macro translates only a `t` from useLingui in the same function. A helper below
// gets its texts from this hook, because a `t` passed in returns empty strings.
function useLabels() {
  const { t } = useLingui();
  return {
    projects: t`Projects`,
    settings: t`Settings`,
    loading: t`Loading`,
    failed: t`Something went wrong. Try again.`,
    tryAgain: t`Try again`,
  };
}
type Labels = ReturnType<typeof useLabels>;

const emptyNavigation = (labels: Labels, settingsHref: string) => ({
  deliver: [],
  observe: [],
  insight: [],
  settings: { label: labels.settings, href: settingsHref },
});

// The guard of /admin (web spec §6). A superadmin sees the installation. A member sees the page
// that does not exist, which names no detail.
export function AdminGuard() {
  const { t } = useLingui();
  const labels = useLabels();
  const state = useSessionState();
  const mine = useQuery(MemberService.method.listMyOrganisations, undefined, {
    enabled: "person" in state && state.member,
  });
  if ("node" in state) return state.node;
  const { person, pathname, onLogout } = state;

  if (!state.member) {
    const shell: ShellContextValue = {
      person: { name: person.name },
      // A superadmin belongs to no organisation.
      organisations: [],
      onLogout,
      currentHref: pathname,
      navigation: {
        installation: [
          {
            label: t`Organisations`,
            href: "/admin/organisations",
            icon: <NavIcon name="organisations" />,
          },
        ],
        deliver: [],
        observe: [],
        insight: [],
        settings: {
          label: t`Settings`,
          href: "/admin/settings",
          icon: <NavIcon name="settings" />,
        },
      },
      settingsNavigation: {
        back: { label: t`Organisations`, href: "/admin/organisations" },
        title: t`Settings`,
        groups: [
          {
            title: t`Installation`,
            entries: [{ label: t`Superadmins`, href: "/admin/settings/superadmins" }],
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

  const waiting = memberWaiting(mine, labels);
  if (waiting) return waiting;
  const shell = memberShell(
    labels,
    person.name,
    pathname,
    onLogout,
    mine.data?.organisations ?? [],
    "",
  );
  return (
    <Guarded
      missingNow
      value={{ shell, missing: { kind: "member-outside" }, breadcrumbs: [], go: "/" }}
    />
  );
}

type MyOrganisations = UseQueryResult<ListMyOrganisationsResponse, ConnectError>;

function memberWaiting(mine: MyOrganisations, labels: Labels) {
  if (mine.isPending) {
    return (
      <EntryLayout>
        <Progress label={labels.loading} />
      </EntryLayout>
    );
  }
  if (mine.error !== null) {
    // An ended session sends the person to the login through the effect of the session.
    return (
      <EntryLayout>
        <Alert>{labels.failed}</Alert>
        <Button onPress={() => void mine.refetch()}>{labels.tryAgain}</Button>
      </EntryLayout>
    );
  }
  return undefined;
}

function memberShell(
  labels: Labels,
  name: string,
  pathname: string,
  onLogout: () => void,
  organisations: { name: string; slug: string }[],
  currentSlug: string,
): ShellContextValue {
  const base = currentSlug === "" ? undefined : `/${currentSlug}`;
  return {
    person: { name },
    organisations: organisations.map((organisation) => ({
      name: organisation.name,
      href: `/${organisation.slug}`,
      isCurrent: organisation.slug === currentSlug,
    })),
    onLogout,
    currentHref: pathname,
    navigation:
      base === undefined
        ? emptyNavigation(labels, "/")
        : {
            ...emptyNavigation(labels, `${base}/settings`),
            deliver: [{ label: labels.projects, href: base }],
          },
    settingsNavigation: {
      back: { label: labels.projects, href: base ?? "/" },
      title: labels.settings,
      groups: [],
    },
  };
}

// The guard of /<slug> (web spec §9d). It finds the organisation in ListMyOrganisations. An
// unknown slug and the slug of another organisation look alike, and a superadmin has no
// organisation at all.
export function OrganisationGuard() {
  const { t } = useLingui();
  const labels = useLabels();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const state = useSessionState();
  const mine = useQuery(MemberService.method.listMyOrganisations, undefined, {
    enabled: "person" in state && state.member,
  });
  if ("node" in state) return state.node;
  const { person, pathname, onLogout } = state;

  if (!state.member) {
    const shell: ShellContextValue = {
      person: { name: person.name },
      organisations: [],
      onLogout,
      currentHref: pathname,
      navigation: {
        installation: [
          {
            label: t`Organisations`,
            href: "/admin/organisations",
            icon: <NavIcon name="organisations" />,
          },
        ],
        ...emptyNavigation(labels, "/admin/settings"),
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

  const waiting = memberWaiting(mine, labels);
  if (waiting) return waiting;
  const organisations = mine.data?.organisations ?? [];
  const organisation = organisations.find((candidate) => candidate.slug === slug);
  if (organisation === undefined) {
    const shell = memberShell(labels, person.name, pathname, onLogout, organisations, "");
    return (
      <Guarded
        missingNow
        value={{ shell, missing: { kind: "member-outside" }, breadcrumbs: [], go: "/" }}
      />
    );
  }
  const shell = memberShell(labels, person.name, pathname, onLogout, organisations, slug);
  return (
    <Guarded
      missingNow={false}
      value={{
        shell,
        missing: { kind: "member-inside", organisation: organisation.name },
        breadcrumbs: [{ label: organisation.name, href: `/${slug}` }, { label: t`Projects` }],
        go: `/${slug}`,
      }}
    />
  );
}

// The guard of every page after login in the first slice. The route of /admin used it before the
// guards were split.
export const SessionGuard = AdminGuard;
