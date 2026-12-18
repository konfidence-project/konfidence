import { timestampDate } from "@bufbuild/protobuf/wkt";
import { createConnectQueryKey, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { keepPreviousData, useQueryClient } from "@tanstack/react-query";
import { MemberService, type Member } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { useState } from "react";
import { Tab, TabList, TabPanel, Tabs } from "react-aria-components";
import { Button } from "../../ui/Button";
import { EmptyState } from "../../ui/EmptyState";
import { LinkCard } from "../../ui/LinkCard";
import { Link } from "../../ui/Link";
import { Page } from "../../ui/Page";
import { formatResourceSegment } from "../../ui/resourceSegment";
import { pageSize, Table, usePageTokens, useShownIndex } from "../../ui/Table";
import { InviteDialog, type InviteResult } from "./inviteDialog";
import { InvitesTab } from "./invites";
import {
  buildFilter,
  ListFilters,
  RowMenu,
  useAccess,
  useDebounced,
  useOrganisation,
  useRoleName,
  useRoleOptions,
  Waiting,
  type LinkCardData,
} from "./roles";

const dateFormat = new Intl.DateTimeFormat("en-GB", { dateStyle: "medium" });

function MembersTab(props: { organisationId: string; slug: string }) {
  const { t } = useLingui();
  const roleName = useRoleName();
  const roles = useRoleOptions(props.organisationId);
  const tokens = usePageTokens();
  const [text, setText] = useState("");
  const [role, setRole] = useState("");
  const settledText = useDebounced(text);
  const filter = buildFilter([
    { field: "text", operator: ":", value: settledText },
    { field: "role", operator: "=", value: role },
  ]);
  const list = useQuery(
    MemberService.method.listMembers,
    { organisationId: props.organisationId, filter, pageSize, pageToken: tokens.token },
    { placeholderData: keepPreviousData },
  );
  const shownIndex = useShownIndex(
    tokens.index,
    list.data !== undefined && !list.isPlaceholderData,
  );
  const members = list.data?.members ?? [];
  const filtered = filter !== "";

  return (
    <div className="flex flex-col gap-4">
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
        allowNone
      />
      {list.data === undefined ? (
        <Waiting
          label={t`Loading`}
          failed={list.error !== null}
          onRetry={() => void list.refetch()}
        />
      ) : members.length === 0 ? (
        <EmptyState title={filtered ? t`No member matches` : t`No members yet`} />
      ) : (
        <Table
          label={t`Members`}
          columns={[
            {
              id: "name",
              header: t`Name`,
              share: 22,
              tone: "name",
              cell: (row: Member) => (
                <Link
                  variant="name"
                  href={`/${props.slug}/settings/members/${formatResourceSegment(row.name, row.accountId)}`}
                >
                  {row.name}
                </Link>
              ),
            },
            {
              id: "email",
              header: t`E-mail address`,
              share: 26,
              tone: "secondary",
              cell: (row) => row.email,
            },
            {
              id: "role",
              header: t`Organisation role`,
              share: 16,
              cell: (row) => roleName(row.organisationRole),
            },
            {
              id: "projects",
              header: t`Projects`,
              share: 10,
              tone: "secondary",
              cell: (row) => String(row.projectCount),
            },
            {
              id: "login",
              header: t`Last login`,
              share: 14,
              tone: "secondary",
              cell: (row) =>
                row.lastLoginTime === undefined
                  ? t`Never`
                  : dateFormat.format(timestampDate(row.lastLoginTime)),
            },
          ]}
          rows={members}
          rowKey={(row) => row.accountId}
          actionHeader={t`Actions`}
          action={(row) => (
            <RowMenu
              name={row.name}
              items={[
                {
                  id: "open",
                  label: t`Open member`,
                  href: `/${props.slug}/settings/members/${formatResourceSegment(row.name, row.accountId)}`,
                },
              ]}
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

// The Members page with its tabs Members and Invites (web spec §9f, D-778, D-784).
export function MembersPage() {
  const { t } = useLingui();
  const organisation = useOrganisation();
  const access = useAccess(organisation.id);
  const queryClient = useQueryClient();
  const [inviting, setInviting] = useState(false);
  // The link lives in the memory of the page only (D-657).
  const [card, setCard] = useState<LinkCardData>();
  const name = organisation.name ?? organisation.slug;

  function invited(result: InviteResult) {
    setInviting(false);
    if (result.kind === "link") {
      setCard({
        title: t`Send this link to ${result.email}`,
        url: result.url,
        expires: result.expires,
      });
    }
    void queryClient.invalidateQueries({
      queryKey: createConnectQueryKey({
        schema: MemberService.method.listInvites,
        cardinality: undefined,
      }),
    });
    void queryClient.invalidateQueries({
      queryKey: createConnectQueryKey({
        schema: MemberService.method.listMembers,
        cardinality: undefined,
      }),
    });
  }

  return (
    <Page
      title={t`Members`}
      breadcrumbs={[
        { label: name, href: `/${organisation.slug}` },
        { label: t`Settings`, href: `/${organisation.slug}/settings` },
        { label: t`Members` },
      ]}
      action={
        access.data?.canInvite ? (
          <Button onPress={() => setInviting(true)}>{t`Invite`}</Button>
        ) : undefined
      }
      section="settings"
    >
      {card === undefined ? null : (
        <LinkCard title={card.title} expires={card.expires} url={card.url} />
      )}
      {organisation.id === undefined ? null : (
        <Tabs className="flex flex-col gap-4">
          <TabList
            aria-label={t`Members and invites`}
            className="flex gap-4 border-b border-border-subtle"
          >
            {[
              { id: "members", label: t`Members` },
              { id: "invites", label: t`Invites` },
            ].map((tab) => (
              <Tab
                key={tab.id}
                id={tab.id}
                className="cursor-default px-1 py-2 text-compact-strong text-text-secondary outline-none data-[focus-visible]:outline-2 data-[selected]:border-b-2 data-[selected]:border-accent-primary data-[selected]:text-text-primary"
              >
                {tab.label}
              </Tab>
            ))}
          </TabList>
          <TabPanel id="members">
            <MembersTab organisationId={organisation.id} slug={organisation.slug} />
          </TabPanel>
          <TabPanel id="invites">
            <InvitesTab
              organisationId={organisation.id}
              permissions={access.data?.permissions ?? []}
              onLink={setCard}
            />
          </TabPanel>
        </Tabs>
      )}
      {inviting && organisation.id !== undefined ? (
        <InviteDialog
          organisationId={organisation.id}
          onClose={() => setInviting(false)}
          onInvited={invited}
        />
      ) : null}
    </Page>
  );
}
