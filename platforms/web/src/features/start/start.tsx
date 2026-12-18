import { Code } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { Navigate, useRouter } from "@tanstack/react-router";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { SetupPhase, SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { useEffect } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { Link } from "../../ui/Link";
import { Progress } from "../../ui/Progress";

// "/" has no page of its own (web spec §6). It leads to the setup, the login, the list of
// organisations of a superadmin, or the organisation of a member (web spec §9d).
export function StartPage() {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const state = useQuery(SetupService.method.getSetupState);
  // not_found is the answer of an installation that is set up (setup spec §6).
  const isSetUp = state.error?.code === Code.NotFound;
  const session = useQuery(AuthService.method.getSession, undefined, { enabled: isSetUp });
  const logout = useMutation(AuthService.method.logout);
  const kind = session.data?.session?.accountKind;
  const isSuperadmin = kind === AccountKind.SUPERADMIN;
  const isMember = kind === AccountKind.MEMBER;
  const hasNoSession = session.error?.code === Code.Unauthenticated;
  const organisations = useQuery(MemberService.method.listMyOrganisations, undefined, {
    enabled: isMember,
  });
  const mine = organisations.data?.organisations;
  const onlySlug = mine?.length === 1 ? mine[0]?.slug : undefined;

  useEffect(() => {
    if (isSuperadmin) router.history.replace("/admin/organisations");
    else if (hasNoSession) router.history.replace("/login");
    else if (onlySlug !== undefined) router.history.replace(`/${onlySlug}`);
  }, [isSuperadmin, hasNoSession, onlySlug, router]);

  async function endSession() {
    try {
      await logout.mutateAsync({});
    } catch {
      // The person leaves in either case. The login shows whether the session is still alive.
    }
    router.history.replace("/login");
    queryClient.clear();
  }

  if (state.data?.setupState?.phase === SetupPhase.REQUIRED) {
    return <Navigate to="/setup" replace />;
  }
  const failed =
    (state.error !== null && !isSetUp) ||
    (session.error !== null && !hasNoSession) ||
    organisations.error !== null;
  if (failed) {
    return (
      <EntryLayout>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button
          onPress={() =>
            void (state.error !== null && !isSetUp
              ? state.refetch()
              : session.error !== null
                ? session.refetch()
                : organisations.refetch())
          }
        >
          {t`Try again`}
        </Button>
      </EntryLayout>
    );
  }
  if (mine !== undefined && mine.length === 0) {
    return (
      <EntryLayout>
        <p className="text-body-regular text-text-primary">
          {t`You do not belong to an organisation.`}
        </p>
        <Button variant="secondary" onPress={() => void endSession()}>
          {t`Log out`}
        </Button>
      </EntryLayout>
    );
  }
  if (mine !== undefined && mine.length > 1) {
    return (
      <EntryLayout title={t`Choose an organisation`}>
        <ul className="flex flex-col gap-3">
          {mine.map((organisation) => (
            <li key={organisation.id}>
              <Link variant="name" href={`/${organisation.slug}`}>
                {organisation.name}
              </Link>
            </li>
          ))}
        </ul>
      </EntryLayout>
    );
  }
  return (
    <EntryLayout>
      <Progress label={t`Loading`} />
    </EntryLayout>
  );
}
