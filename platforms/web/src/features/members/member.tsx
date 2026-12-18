import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code } from "@connectrpc/connect";
import { createConnectQueryKey, useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { BindingService } from "kden-api/konfidence/access/v1alpha1/binding_service_pb";
import type { Binding } from "kden-api/konfidence/access/v1alpha1/binding_service_pb";
import { Role } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import {
  MemberService,
  type MemberSession,
} from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { useEffect, useState } from "react";
import { Alert } from "../../ui/Alert";
import { isStaleEtag, reasonOf } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { Dialog } from "../../ui/Dialog";
import { EmptyState } from "../../ui/EmptyState";
import { Link } from "../../ui/Link";
import { LinkCard } from "../../ui/LinkCard";
import { Page } from "../../ui/Page";
import { formatResourceSegment, parseResourceSegment } from "../../ui/resourceSegment";
import { StaleBanner } from "../../ui/StaleBanner";
import { SudoCancelledError, useSudo } from "../../ui/sudo";
import { Table } from "../../ui/Table";
import { ChangeRoleDialog } from "./inviteDialog";
import {
  RowMenu,
  useAccess,
  useOrganisation,
  useRoleName,
  useRoleOptions,
  useSegmentAfter,
  Waiting,
  type LinkCardData,
} from "./roles";

const dateTimeFormat = new Intl.DateTimeFormat("en-GB", {
  dateStyle: "medium",
  timeStyle: "short",
});

// Browser and system from the user agent. An agent that nothing matches shows as it is.
function describeAgent(agent: string): string {
  const browsers: [RegExp, string][] = [
    [/Edg\//, "Edge"],
    [/OPR\//, "Opera"],
    [/Firefox\//, "Firefox"],
    [/Chrome\//, "Chrome"],
    [/Safari\//, "Safari"],
  ];
  const systems: [RegExp, string][] = [
    [/Windows/, "Windows"],
    [/Android/, "Android"],
    [/iPhone|iPad/, "iOS"],
    [/Mac OS X/, "macOS"],
    [/Linux/, "Linux"],
  ];
  const browser = browsers.find(([pattern]) => pattern.test(agent))?.[1];
  const system = systems.find(([pattern]) => pattern.test(agent))?.[1];
  if (browser === undefined && system === undefined) return agent;
  return [browser, system].filter(Boolean).join(" · ");
}

function Section(props: { title: string; children: React.ReactNode }) {
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-heading-h3 text-text-primary">{props.title}</h2>
      {props.children}
    </section>
  );
}

// One member of the organisation (web spec §9f, D-778, D-785).
export function MemberPage() {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const runSudo = useSudo();
  const roleName = useRoleName();
  const organisation = useOrganisation();
  const segment = useSegmentAfter("members");
  const accountId = parseResourceSegment(segment, "acc");
  const access = useAccess(organisation.id);
  const roles = useRoleOptions(organisation.id);
  const session = useQuery(AuthService.method.getSession);
  const member = useQuery(
    MemberService.method.getMember,
    { organisationId: organisation.id ?? "", accountId: accountId ?? "" },
    { enabled: organisation.id !== undefined && accountId !== undefined },
  );
  const projects = useQuery(
    ProjectService.method.listProjects,
    { organisationId: organisation.id ?? "", pageSize: 1000 },
    { enabled: organisation.id !== undefined },
  );
  const updateBinding = useMutation(BindingService.method.updateBinding);
  const deleteBinding = useMutation(BindingService.method.deleteBinding);
  const removeMember = useMutation(MemberService.method.removeMember);
  const endSessions = useMutation(MemberService.method.endMemberSessions);
  const createReset = useMutation(MemberService.method.createMemberResetLink);

  const [changing, setChanging] = useState<Binding>();
  const [stale, setStale] = useState(false);
  const [failed, setFailed] = useState<string>();
  const [confirmingRemove, setConfirmingRemove] = useState(false);
  const [resetting, setResetting] = useState(false);
  const [resetCard, setResetCard] = useState<LinkCardData>();
  const [loggedOut, setLoggedOut] = useState(false);

  const slug = organisation.slug;
  const found = member.data?.member;
  const canonical =
    found === undefined ? undefined : formatResourceSegment(found.name, found.accountId);
  // An old name changes to the current one, after the read answered (web spec §6).
  useEffect(() => {
    if (canonical !== undefined && canonical !== segment) {
      router.history.replace(`/${slug}/settings/members/${canonical}`);
    }
  }, [canonical, segment, slug, router]);

  // The last Administrator stays. The page asks the list only for a member who is one.
  const isAdministrator = found?.organisationRole === Role.ADMINISTRATOR;
  const administrators = useQuery(
    MemberService.method.listMembers,
    { organisationId: organisation.id ?? "", filter: 'role = "administrator"', pageSize: 1 },
    { enabled: organisation.id !== undefined && isAdministrator },
  );

  const name = organisation.name ?? slug;
  const breadcrumbs = [
    { label: name, href: `/${slug}` },
    { label: t`Settings`, href: `/${slug}/settings` },
    { label: t`Members`, href: `/${slug}/settings/members` },
    { label: found?.name ?? t`Member` },
  ];

  if (accountId === undefined || (member.error !== null && member.error.code === Code.NotFound)) {
    return (
      <Page title={t`Member`} breadcrumbs={breadcrumbs.slice(0, 3)} section="settings">
        <EmptyState title={t`This member does not exist`} />
      </Page>
    );
  }
  if (found === undefined || organisation.id === undefined) {
    return (
      <Page title={t`Member`} breadcrumbs={breadcrumbs} section="settings">
        <Waiting
          label={t`Loading`}
          failed={member.error !== null}
          onRetry={() => void member.refetch()}
        />
      </Page>
    );
  }

  const organisationId = organisation.id;
  const own = session.data?.session?.accountId === found.accountId;
  const permissions = access.data?.permissions ?? [];
  const canBind = permissions.includes("role.bind");
  const lastAdministrator = isAdministrator && (administrators.data?.totalSize ?? 2) <= 1;
  const bindings = member.data?.bindings ?? [];
  const sessions = member.data?.sessions ?? [];

  function projectName(projectId: string): string {
    return projects.data?.projects.find((project) => project.id === projectId)?.name ?? projectId;
  }

  async function reload() {
    await member.refetch();
  }

  async function run(call: () => Promise<unknown>): Promise<boolean> {
    setFailed(undefined);
    try {
      await runSudo(call);
      return true;
    } catch (err) {
      // A closed sudo dialog saves nothing.
      if (err instanceof SudoCancelledError) return false;
      if (isStaleEtag(err)) setStale(true);
      else if (reasonOf(err) === "LAST_ADMINISTRATOR") {
        setFailed(t`The organisation needs at least one Administrator.`);
      } else setFailed(t`Something went wrong. Try again.`);
      return false;
    }
  }

  async function remove() {
    const done = await run(() =>
      removeMember.mutateAsync({ organisationId, accountId: found?.accountId ?? "" }),
    );
    if (!done) return;
    await queryClient.invalidateQueries({
      queryKey: createConnectQueryKey({
        schema: MemberService.method.listMembers,
        cardinality: undefined,
      }),
    });
    router.history.push(`/${slug}/settings/members`);
  }

  async function logOutEverywhere() {
    setLoggedOut(false);
    const done = await run(() =>
      endSessions.mutateAsync({ organisationId, accountId: found?.accountId ?? "" }),
    );
    if (done) {
      setLoggedOut(true);
      await reload();
    }
  }

  async function createResetLink() {
    const response = await (async () => {
      let created: Awaited<ReturnType<typeof createReset.mutateAsync>> | undefined;
      const done = await run(async () => {
        created = await createReset.mutateAsync({
          organisationId,
          accountId: found?.accountId ?? "",
        });
      });
      return done ? created : undefined;
    })();
    const link = response?.link;
    if (link?.expireTime === undefined) return;
    setResetCard({
      title: t`Send this link to ${link.email}`,
      url: link.url,
      expires: timestampDate(link.expireTime),
    });
  }

  async function removeRole(binding: Binding) {
    const done = await run(() =>
      deleteBinding.mutateAsync({
        organisationId,
        projectId: binding.projectId,
        id: binding.id,
        etag: binding.etag,
      }),
    );
    if (done) await reload();
  }

  async function changeRole(binding: Binding, next: Role) {
    try {
      await runSudo(() =>
        updateBinding.mutateAsync({
          organisationId,
          projectId: binding.projectId,
          binding: { id: binding.id, role: next, etag: binding.etag },
          updateMask: { paths: ["role"] },
        }),
      );
    } catch (err) {
      if (isStaleEtag(err)) {
        setChanging(undefined);
        setStale(true);
        return;
      }
      throw err;
    }
    setChanging(undefined);
    await reload();
  }

  return (
    <Page title={found.name} breadcrumbs={breadcrumbs} section="settings">
      <p className="text-body-regular text-text-secondary">{found.email}</p>
      {stale ? (
        <StaleBanner
          onReload={() => {
            setStale(false);
            void reload();
          }}
        />
      ) : null}
      {failed === undefined ? null : <Alert>{failed}</Alert>}

      <Section title={t`Roles`}>
        {bindings.length === 0 ? (
          <EmptyState title={t`No roles`} />
        ) : (
          <Table
            label={t`Roles of ${found.name}`}
            columns={[
              {
                id: "scope",
                header: t`Scope`,
                share: 50,
                tone: "name",
                cell: (row: Binding) =>
                  row.projectId === "" ? t`Organisation` : projectName(row.projectId),
              },
              { id: "role", header: t`Role`, share: 40, cell: (row) => roleName(row.role) },
            ]}
            rows={bindings}
            rowKey={(row) => row.id}
            actionHeader={t`Actions`}
            action={(row) => (
              <RowMenu
                name={roleName(row.role)}
                items={
                  canBind && !own
                    ? [
                        { id: "change", label: t`Change role`, onAction: () => setChanging(row) },
                        {
                          id: "remove",
                          label: t`Remove role`,
                          onAction: () => void removeRole(row),
                        },
                      ]
                    : []
                }
              />
            )}
          />
        )}
      </Section>

      <Section title={t`Sessions`}>
        {sessions.length === 0 ? (
          <EmptyState title={t`No sessions`} />
        ) : (
          <Table
            label={t`Sessions`}
            columns={[
              {
                id: "agent",
                header: t`Browser and system`,
                share: 30,
                tone: "name",
                cell: (row: MemberSession) => describeAgent(row.userAgent),
              },
              {
                id: "ip",
                header: t`IP address`,
                share: 18,
                tone: "secondary",
                cell: (row) => row.ipAddress,
              },
              {
                id: "login",
                header: t`Logged in`,
                share: 22,
                tone: "secondary",
                cell: (row) =>
                  row.loginTime === undefined
                    ? ""
                    : dateTimeFormat.format(timestampDate(row.loginTime)),
              },
              {
                id: "active",
                header: t`Last active`,
                share: 22,
                tone: "secondary",
                cell: (row) =>
                  row.lastActiveTime === undefined
                    ? ""
                    : dateTimeFormat.format(timestampDate(row.lastActiveTime)),
              },
            ]}
            rows={sessions}
            rowKey={(row) => `${row.ipAddress}-${row.userAgent}-${String(row.loginTime?.seconds)}`}
          />
        )}
      </Section>

      <Section title={t`Actions`}>
        {own ? (
          <Link href="/account/overview">{t`Account settings`}</Link>
        ) : canBind ? (
          <div className="flex flex-col gap-3">
            <div className="flex flex-wrap gap-2">
              <Button
                variant="secondary"
                isDisabled={lastAdministrator}
                onPress={() => setConfirmingRemove(true)}
              >
                {t`Remove`}
              </Button>
              {member.data?.resettable ? (
                <Button variant="secondary" onPress={() => setResetting(true)}>
                  {t`Create reset link`}
                </Button>
              ) : null}
              <Button variant="secondary" onPress={() => void logOutEverywhere()}>
                {t`Log out everywhere`}
              </Button>
            </div>
            {lastAdministrator ? (
              <p className="text-meta-regular text-text-secondary">
                {t`The last Administrator cannot be removed.`}
              </p>
            ) : null}
            {member.data?.resettable ? null : (
              <p className="text-meta-regular text-text-secondary">
                {t`A superadmin resets this member, because they belong to more than one organisation.`}
              </p>
            )}
            {loggedOut ? (
              <p role="status" className="text-body-regular text-text-secondary">
                {t`${found.name} is logged out everywhere.`}
              </p>
            ) : null}
          </div>
        ) : null}
      </Section>

      {confirmingRemove ? (
        <Dialog title={t`Remove ${found.name}`} onClose={() => setConfirmingRemove(false)}>
          <p className="text-body-regular text-text-secondary">
            {t`${found.name} loses every role in ${name} and every login.`}
          </p>
          <div className="flex justify-end gap-2">
            <Button variant="plain" onPress={() => setConfirmingRemove(false)}>
              {t`Cancel`}
            </Button>
            <Button
              onPress={() => {
                setConfirmingRemove(false);
                void remove();
              }}
            >
              {t`Remove`}
            </Button>
          </div>
        </Dialog>
      ) : null}

      {resetting ? (
        <Dialog
          title={t`Create reset link`}
          onClose={() => {
            setResetting(false);
            setResetCard(undefined);
          }}
        >
          <p className="text-body-regular text-text-secondary">
            {t`When ${found.name} finishes the reset, every login of ${found.name} ends.`}
          </p>
          {resetCard === undefined ? (
            <div className="flex justify-end gap-2">
              <Button variant="plain" onPress={() => setResetting(false)}>
                {t`Cancel`}
              </Button>
              <Button onPress={() => void createResetLink()}>{t`Create link`}</Button>
            </div>
          ) : (
            <>
              <LinkCard title={resetCard.title} expires={resetCard.expires} url={resetCard.url} />
              <div className="flex justify-end">
                <Button
                  onPress={() => {
                    setResetting(false);
                    setResetCard(undefined);
                  }}
                >
                  {t`Close`}
                </Button>
              </div>
            </>
          )}
        </Dialog>
      ) : null}

      {changing === undefined ? null : (
        <ChangeRoleDialog
          title={t`Change the role of ${found.name}`}
          scope={changing.projectId === "" ? "organisation" : "project"}
          roles={roles ?? []}
          held={permissions}
          current={changing.role}
          onClose={() => setChanging(undefined)}
          onSave={(next) => changeRole(changing, next)}
        />
      )}
    </Page>
  );
}
