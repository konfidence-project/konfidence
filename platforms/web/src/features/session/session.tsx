import { Code, ConnectError } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { Outlet, useLocation, useRouter } from "@tanstack/react-router";
import { AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { useEffect, useRef } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { NavIcon } from "../../ui/NavIcon";
import { ShellProvider, type ShellContextValue } from "../../ui/Page";
import { Progress } from "../../ui/Progress";

function isUnauthenticated(error: unknown): boolean {
  return error instanceof ConnectError && error.code === Code.Unauthenticated;
}

// The guard of every page after login (web spec §7, plan 04). It opens the login when the session
// is gone, whether GetSession says so or any later query or mutation does, and it gives the pages
// the person, the navigation, and the logout through the context of ui/.
export function SessionGuard() {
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
    return (
      <EntryLayout>
        <Progress label={t`Loading`} />
      </EntryLayout>
    );
  }
  const person = session.data?.session;
  if (session.error !== null || person === undefined) {
    return (
      <EntryLayout>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void session.refetch()}>{t`Try again`}</Button>
      </EntryLayout>
    );
  }

  const shell: ShellContextValue = {
    person: { name: person.name },
    // A superadmin belongs to no organisation.
    organisations: [],
    onLogout: () => void endSession(),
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
      settings: { label: t`Settings`, href: "/admin/settings", icon: <NavIcon name="settings" /> },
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
    <ShellProvider value={shell}>
      <Outlet />
    </ShellProvider>
  );
}
