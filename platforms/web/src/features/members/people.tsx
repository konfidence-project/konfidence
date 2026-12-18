import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { keepPreviousData } from "@tanstack/react-query";
import {
  BindingService,
  type Binding,
} from "kden-api/konfidence/access/v1alpha1/binding_service_pb";
import { Code } from "@connectrpc/connect";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EmptyState } from "../../ui/EmptyState";
import { LinkCard } from "../../ui/LinkCard";
import { Page } from "../../ui/Page";
import { parseResourceSegment } from "../../ui/resourceSegment";
import { StaleBanner } from "../../ui/StaleBanner";
import { isStaleEtag } from "../../ui/apiError";
import { SudoCancelledError, useSudo } from "../../ui/sudo";
import { pageSize, Table, usePageTokens, useShownIndex } from "../../ui/Table";
import { ChangeRoleDialog, InviteDialog, type InviteResult } from "./inviteDialog";
import {
  buildFilter,
  ListFilters,
  RowMenu,
  useAccess,
  useDebounced,
  useOrganisation,
  useRoleName,
  useRoleOptions,
  useSegmentAfter,
  Waiting,
  type LinkCardData,
} from "./roles";

// The people of one project (web spec §9e). The organisation roles that count here show as inherited.
export function PeoplePage() {
  const { t } = useLingui();
  const organisation = useOrganisation();
  const roleName = useRoleName();
  const runSudo = useSudo();
  const segment = useSegmentAfter("projects");
  const projectId = parseResourceSegment(segment, "prj");
  const roles = useRoleOptions(organisation.id);
  const access = useAccess(organisation.id, projectId);
  const project = useQuery(
    ProjectService.method.getProject,
    { projectId: projectId ?? "" },
    { enabled: projectId !== undefined },
  );
  const tokens = usePageTokens();
  const [text, setText] = useState("");
  const [role, setRole] = useState("");
  const filter = buildFilter([
    { field: "text", operator: ":", value: useDebounced(text) },
    { field: "role", operator: "=", value: role },
  ]);
  const list = useQuery(
    BindingService.method.listBindings,
    {
      organisationId: organisation.id ?? "",
      projectId: projectId ?? "",
      filter,
      pageSize,
      pageToken: tokens.token,
      includeInherited: true,
    },
    {
      enabled: organisation.id !== undefined && projectId !== undefined,
      placeholderData: keepPreviousData,
    },
  );
  const shownIndex = useShownIndex(
    tokens.index,
    list.data !== undefined && !list.isPlaceholderData,
  );
  const updateBinding = useMutation(BindingService.method.updateBinding);
  const deleteBinding = useMutation(BindingService.method.deleteBinding);
  const [inviting, setInviting] = useState(false);
  const [changing, setChanging] = useState<Binding>();
  const [card, setCard] = useState<LinkCardData>();
  const [stale, setStale] = useState(false);
  const [failed, setFailed] = useState(false);

  const slug = organisation.slug;
  const base = `/${slug}/projects/${segment}`;
  const projectName = project.data?.project?.name ?? "";
  const breadcrumbs = [
    { label: organisation.name ?? slug, href: `/${slug}` },
    { label: projectName, href: base },
    { label: t`Settings`, href: `${base}/settings` },
    { label: t`People` },
  ];

  const missing =
    projectId === undefined ||
    (access.error !== null && access.error.code === Code.NotFound) ||
    (project.error !== null && project.error.code === Code.NotFound);
  if (missing) {
    return (
      <Page title={t`People`} breadcrumbs={breadcrumbs.slice(0, 1)} section="settings">
        <EmptyState title={t`This page does not exist`} text={t`Or you have no access to it.`} />
      </Page>
    );
  }

  const permissions = access.data?.permissions ?? [];
  const canBind = permissions.includes("role.bind");

  function invited(result: InviteResult) {
    setInviting(false);
    if (result.kind === "link") {
      setCard({
        title: t`Send this link to ${result.email}`,
        url: result.url,
        expires: result.expires,
      });
    } else {
      // The member shows in People at once (D-796).
      void list.refetch();
    }
  }

  async function remove(binding: Binding) {
    if (organisation.id === undefined || projectId === undefined) return;
    setFailed(false);
    try {
      await runSudo(() =>
        deleteBinding.mutateAsync({
          organisationId: organisation.id ?? "",
          projectId,
          id: binding.id,
          etag: binding.etag,
        }),
      );
      await list.refetch();
    } catch (err) {
      if (err instanceof SudoCancelledError) return;
      if (isStaleEtag(err)) setStale(true);
      else setFailed(true);
    }
  }

  async function changeRole(binding: Binding, next: Binding["role"]) {
    if (organisation.id === undefined || projectId === undefined) return;
    try {
      await runSudo(() =>
        updateBinding.mutateAsync({
          organisationId: organisation.id ?? "",
          projectId,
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
    await list.refetch();
  }

  const bindings = list.data?.bindings ?? [];
  return (
    <Page
      title={t`People`}
      breadcrumbs={breadcrumbs}
      action={
        access.data?.canInvite ? (
          <Button onPress={() => setInviting(true)}>{t`Invite`}</Button>
        ) : undefined
      }
      section="settings"
    >
      {stale ? (
        <StaleBanner
          onReload={() => {
            setStale(false);
            void list.refetch();
          }}
        />
      ) : null}
      {failed ? <Alert>{t`Something went wrong. Try again.`}</Alert> : null}
      {card === undefined ? null : (
        <LinkCard title={card.title} expires={card.expires} url={card.url} />
      )}
      <ListFilters
        text={text}
        onText={(value) => {
          setText(value);
          tokens.reset();
        }}
        role={role}
        onRole={(value) => {
          setRole(value);
          tokens.reset();
        }}
        roles={roles ?? []}
      />
      {list.data === undefined ? (
        <Waiting
          label={t`Loading`}
          failed={list.error !== null}
          onRetry={() => void list.refetch()}
        />
      ) : bindings.length === 0 ? (
        <EmptyState title={filter === "" ? t`No people yet` : t`Nobody matches`} />
      ) : (
        <Table
          label={t`People`}
          columns={[
            {
              id: "name",
              header: t`Name`,
              share: 26,
              tone: "name",
              cell: (row: Binding) => row.name,
            },
            {
              id: "email",
              header: t`E-mail address`,
              share: 30,
              tone: "secondary",
              cell: (row) => row.email,
            },
            {
              id: "role",
              header: t`Role`,
              share: 30,
              cell: (row) =>
                row.inherited
                  ? t`${roleName(row.role)} (inherited from the organisation)`
                  : roleName(row.role),
            },
          ]}
          rows={bindings}
          rowKey={(row) => row.id}
          actionHeader={t`Actions`}
          action={(row) => (
            <RowMenu
              name={row.name}
              items={
                // An inherited role changes on the member page (web spec §9e).
                canBind && !row.inherited
                  ? [
                      { id: "change", label: t`Change role`, onAction: () => setChanging(row) },
                      {
                        id: "remove",
                        label: t`Remove from project`,
                        onAction: () => void remove(row),
                      },
                    ]
                  : []
              }
            />
          )}
          pager={{
            index: shownIndex,
            total: list.data.totalSize,
            hasNext: list.data.nextPageToken !== "",
            onPrevious: tokens.previous,
            onNext: () => tokens.next(list.data?.nextPageToken ?? ""),
          }}
        />
      )}
      {inviting && organisation.id !== undefined ? (
        <InviteDialog
          organisationId={organisation.id}
          projectId={projectId}
          onClose={() => setInviting(false)}
          onInvited={invited}
        />
      ) : null}
      {changing === undefined ? null : (
        <ChangeRoleDialog
          title={t`Change the role of ${changing.name}`}
          scope="project"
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
