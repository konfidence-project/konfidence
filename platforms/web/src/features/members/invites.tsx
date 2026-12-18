import { timestampDate } from "@bufbuild/protobuf/wkt";
import { createConnectQueryKey, useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { keepPreviousData, useQueryClient } from "@tanstack/react-query";
import { OrganisationSettingsService } from "kden-api/konfidence/organisation/v1alpha1/organisation_settings_service_pb";
import { MemberService, type Invite } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { useId, useState } from "react";
import { Switch } from "react-aria-components";
import { Alert } from "../../ui/Alert";
import { isStaleEtag } from "../../ui/apiError";
import { EmptyState } from "../../ui/EmptyState";
import { StaleBanner } from "../../ui/StaleBanner";
import { SudoCancelledError, useSudo } from "../../ui/sudo";
import { pageSize, Table, usePageTokens, useShownIndex } from "../../ui/Table";
import { inputClass, TextField } from "../../ui/TextField";
import {
  buildFilter,
  RowMenu,
  useDebounced,
  useRoleName,
  Waiting,
  type LinkCardData,
} from "./roles";

const dateFormat = new Intl.DateTimeFormat("en-GB", { dateStyle: "medium" });

// The switch of D-784. Without `organisation.edit` it stays visible and disabled.
function ProjectOwnersSwitch(props: { organisationId: string; canEdit: boolean }) {
  const { t } = useLingui();
  const settings = useQuery(OrganisationSettingsService.method.getOrganisationSettings, {
    organisationId: props.organisationId,
  });
  const update = useMutation(OrganisationSettingsService.method.updateOrganisationSettings);
  const [stale, setStale] = useState(false);
  const [failed, setFailed] = useState(false);
  const current = settings.data?.settings;
  // A person without `organisation.read` cannot read the switch, so it does not show.
  if (current === undefined) return null;

  async function change(value: boolean) {
    setFailed(false);
    try {
      await update.mutateAsync({
        settings: {
          organisationId: props.organisationId,
          projectOwnersInvite: value,
          etag: current?.etag ?? "",
        },
        updateMask: { paths: ["project_owners_invite"] },
      });
      setStale(false);
      await settings.refetch();
    } catch (err) {
      if (isStaleEtag(err)) setStale(true);
      else setFailed(true);
    }
  }

  return (
    <div className="flex flex-col gap-2">
      {stale ? (
        <StaleBanner
          onReload={() => {
            setStale(false);
            void settings.refetch();
          }}
        />
      ) : null}
      {failed ? <Alert>{t`Something went wrong. Try again.`}</Alert> : null}
      <Switch
        isSelected={current.projectOwnersInvite}
        isDisabled={!props.canEdit || update.isPending}
        onChange={(value) => void change(value)}
        className="flex items-center gap-3 text-body-regular text-text-primary data-[disabled]:text-text-disabled"
      >
        {t`Project owners may add people to their projects`}
      </Switch>
    </div>
  );
}

// The Invites tab of web spec §9f.
export function InvitesTab(props: {
  organisationId: string;
  permissions: string[];
  onLink: (card: LinkCardData) => void;
}) {
  const { t } = useLingui();
  const roleName = useRoleName();
  const runSudo = useSudo();
  const queryClient = useQueryClient();
  const tokens = usePageTokens();
  const projectId = useId();
  const [text, setText] = useState("");
  const [project, setProject] = useState("");
  const [failed, setFailed] = useState(false);
  const filter = buildFilter([
    { field: "text", operator: ":", value: useDebounced(text) },
    { field: "project_id", operator: "=", value: project },
  ]);
  const list = useQuery(
    MemberService.method.listInvites,
    { organisationId: props.organisationId, filter, pageSize, pageToken: tokens.token },
    { placeholderData: keepPreviousData },
  );
  const shownIndex = useShownIndex(
    tokens.index,
    list.data !== undefined && !list.isPlaceholderData,
  );
  const projects = useQuery(ProjectService.method.listProjects, {
    organisationId: props.organisationId,
    pageSize: 1000,
  });
  const renew = useMutation(MemberService.method.renewInvite);
  const end = useMutation(MemberService.method.endInvite);
  const canBind = props.permissions.includes("role.bind");

  async function newLink(invite: Invite) {
    setFailed(false);
    try {
      const response = await runSudo(() =>
        renew.mutateAsync({ organisationId: props.organisationId, inviteId: invite.id }),
      );
      const link = response.inviteLink;
      if (link?.expireTime === undefined) return;
      props.onLink({
        title: t`Send this link to ${link.email}`,
        url: link.url,
        expires: timestampDate(link.expireTime),
      });
      await queryClient.invalidateQueries({
        queryKey: createConnectQueryKey({
          schema: MemberService.method.listInvites,
          cardinality: undefined,
        }),
      });
    } catch (err) {
      if (!(err instanceof SudoCancelledError)) setFailed(true);
    }
  }

  async function endInvite(invite: Invite) {
    setFailed(false);
    try {
      await runSudo(() =>
        end.mutateAsync({ organisationId: props.organisationId, inviteId: invite.id }),
      );
      await queryClient.invalidateQueries({
        queryKey: createConnectQueryKey({
          schema: MemberService.method.listInvites,
          cardinality: undefined,
        }),
      });
    } catch (err) {
      if (!(err instanceof SudoCancelledError)) setFailed(true);
    }
  }

  const invites = list.data?.invites ?? [];
  return (
    <div className="flex flex-col gap-4">
      <ProjectOwnersSwitch
        organisationId={props.organisationId}
        canEdit={props.permissions.includes("organisation.edit")}
      />
      <div className="flex flex-col gap-3 lg:flex-row lg:items-end">
        <div className="lg:w-72">
          <TextField
            label={t`Search`}
            value={text}
            onChange={(value) => {
              setText(value);
              tokens.reset();
            }}
          />
        </div>
        <div className="flex flex-col gap-1 lg:w-56">
          <label htmlFor={projectId} className="text-compact-strong text-text-primary">
            {t`Project`}
          </label>
          <select
            id={projectId}
            value={project}
            onChange={(event) => {
              setProject(event.target.value);
              tokens.reset();
            }}
            className={`${inputClass} text-body-regular`}
          >
            <option value="">{t`Any scope`}</option>
            {(projects.data?.projects ?? []).map((candidate) => (
              <option key={candidate.id} value={candidate.id}>
                {candidate.name}
              </option>
            ))}
          </select>
        </div>
      </div>
      {failed ? <Alert>{t`Something went wrong. Try again.`}</Alert> : null}
      {list.data === undefined ? (
        <Waiting
          label={t`Loading`}
          failed={list.error !== null}
          onRetry={() => void list.refetch()}
        />
      ) : invites.length === 0 && tokens.index === 0 ? (
        <EmptyState title={t`No open invites`} />
      ) : (
        <Table
          label={t`Invites`}
          columns={[
            {
              id: "email",
              header: t`E-mail address`,
              share: 26,
              tone: "name",
              cell: (row: Invite) => row.email,
            },
            { id: "role", header: t`Role`, share: 14, cell: (row) => roleName(row.role) },
            {
              id: "scope",
              header: t`Scope`,
              share: 18,
              tone: "secondary",
              cell: (row) => (row.projectId === "" ? t`Organisation` : row.projectName),
            },
            {
              id: "inviter",
              header: t`Invited by`,
              share: 16,
              tone: "secondary",
              cell: (row) => row.inviterName,
            },
            {
              id: "expires",
              header: t`Expires`,
              share: 14,
              tone: "secondary",
              cell: (row) =>
                row.expired || row.expireTime === undefined
                  ? t`Expired`
                  : dateFormat.format(timestampDate(row.expireTime)),
            },
          ]}
          rows={invites}
          rowKey={(row) => row.id}
          actionHeader={t`Actions`}
          action={(row) => (
            <RowMenu
              name={row.email}
              items={
                canBind
                  ? [
                      { id: "renew", label: t`New link`, onAction: () => void newLink(row) },
                      { id: "end", label: t`End invite`, onAction: () => void endInvite(row) },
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
    </div>
  );
}
