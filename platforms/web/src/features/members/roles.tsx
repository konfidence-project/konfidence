import { useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useLocation, useParams } from "@tanstack/react-router";
import { Role, RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { useEffect, useId, useState, type ReactNode } from "react";
import { Menu, MenuItem, MenuTrigger, Popover } from "react-aria-components";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EmptyState } from "../../ui/EmptyState";
import { Page } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import type { RoleOption } from "../../ui/RolePicker";
import { Table } from "../../ui/Table";
import { inputClass, TextField } from "../../ui/TextField";

// This file holds the Roles page, and what every page of the feature shares: the organisation of the
// URL, the access of the person, the names of the roles, the filter of a list, and the row menu.

export type LinkCardData = { title: string; url: string; expires: Date };

// The organisation of the URL. The guard of the routes has read ListMyOrganisations, so this finds it
// in the cache.
export function useOrganisation(): { slug: string; id?: string; name?: string } {
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const mine = useQuery(MemberService.method.listMyOrganisations);
  const found = mine.data?.organisations.find((organisation) => organisation.slug === slug);
  return { slug, id: found?.id, name: found?.name };
}

// The segment that follows a marker of the path, such as the project after `projects`.
export function useSegmentAfter(marker: string): string {
  const { pathname } = useLocation();
  const parts = pathname.split("/");
  return parts[parts.indexOf(marker) + 1] ?? "";
}

// GetMyAccess of a scope. An empty project is the organisation (web spec §9g).
export function useAccess(organisationId: string | undefined, projectId = "") {
  return useQuery(
    RoleService.method.getMyAccess,
    { organisationId: organisationId ?? "", projectId },
    { enabled: organisationId !== undefined },
  );
}

export function useRoleName(): (role: Role) => string {
  const { t } = useLingui();
  return (role) => {
    switch (role) {
      case Role.ADMINISTRATOR:
        return t`Administrator`;
      case Role.PROJECT_OWNER:
        return t`Project owner`;
      case Role.PRODUCT_MANAGER:
        return t`Product manager`;
      case Role.DEVELOPER:
        return t`Developer`;
      case Role.VIEWER:
        return t`Viewer`;
      default:
        return t`No role`;
    }
  };
}

// The names of a role in a filter (member spec §6a).
const filterNames: Partial<Record<Role, string>> = {
  [Role.ADMINISTRATOR]: "administrator",
  [Role.PROJECT_OWNER]: "project_owner",
  [Role.PRODUCT_MANAGER]: "product_manager",
  [Role.DEVELOPER]: "developer",
  [Role.VIEWER]: "viewer",
};

// The roles in the order of ListRoles, ready for the role picker.
export function useRoleOptions(organisationId: string | undefined): RoleOption<Role>[] | undefined {
  const roleName = useRoleName();
  const list = useQuery(
    RoleService.method.listRoles,
    { organisationId: organisationId ?? "" },
    { enabled: organisationId !== undefined },
  );
  return list.data?.roles.map((info) => ({
    value: info.role,
    name: roleName(info.role),
    permissions: info.permissions,
    organisationOnly: info.organisationOnly,
  }));
}

// A filter value is a quoted string with `\"` and `\\` as its only escapes (listfilter spec).
function quote(value: string): string {
  return `"${value.replaceAll("\\", "\\\\").replaceAll('"', '\\"')}"`;
}

// Builds `text : "jo" AND role = "developer"`. A term without a value stays out.
export function buildFilter(terms: { field: string; operator: ":" | "="; value: string }[]) {
  return terms
    .filter((term) => term.value !== "")
    .map((term) => `${term.field} ${term.operator} ${quote(term.value)}`)
    .join(" AND ");
}

// The filter value of the role select: a role name, `none`, or empty for every role.
export function roleFilterValue(choice: string): string {
  return choice;
}

export function useDebounced<T>(value: T, delayMs = 300): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = window.setTimeout(() => setSettled(value), delayMs);
    return () => window.clearTimeout(timer);
  }, [value, delayMs]);
  return settled;
}

// Search and the filter by role. The caller starts at the first page when either changes (web spec §9j).
export function ListFilters(props: {
  text: string;
  onText: (value: string) => void;
  role: string;
  onRole: (value: string) => void;
  roles: RoleOption<Role>[];
  // Members may hold no role on the organisation.
  allowNone?: boolean;
  children?: ReactNode;
}) {
  const { t } = useLingui();
  const roleId = useId();
  return (
    <div className="flex flex-col gap-3 lg:flex-row lg:items-end">
      <div className="lg:w-72">
        <TextField label={t`Search`} value={props.text} onChange={props.onText} />
      </div>
      <div className="flex flex-col gap-1 lg:w-56">
        <label htmlFor={roleId} className="text-compact-strong text-text-primary">
          {t`Role`}
        </label>
        <select
          id={roleId}
          value={props.role}
          onChange={(event) => props.onRole(event.target.value)}
          className={`${inputClass} text-body-regular`}
        >
          <option value="">{t`Any role`}</option>
          {props.roles.map((role) => (
            <option key={role.value} value={filterNames[role.value] ?? ""}>
              {role.name}
            </option>
          ))}
          {props.allowNone ? <option value="none">{t`No role`}</option> : null}
        </select>
      </div>
      {props.children}
    </div>
  );
}

export type MenuAction = { id: string; label: string; href?: string; onAction?: () => void };

// The row menu of a data table (web spec §9j). A row without an action gets no menu at all.
export function RowMenu(props: { name: string; items: MenuAction[] }) {
  const { t } = useLingui();
  if (props.items.length === 0) return null;
  return (
    <MenuTrigger>
      <Button variant="plain" aria-label={t`Actions for ${props.name}`}>
        <svg aria-hidden="true" viewBox="0 0 16 16" className="size-4 fill-current">
          <circle cx="3" cy="8" r="1.4" />
          <circle cx="8" cy="8" r="1.4" />
          <circle cx="13" cy="8" r="1.4" />
        </svg>
      </Button>
      <Popover className="w-48 rounded-lg border border-border-default bg-surface-default p-2 shadow-md">
        <Menu
          className="outline-none"
          onAction={(key) => props.items.find((item) => item.id === key)?.onAction?.()}
        >
          {props.items.map((item) => (
            <MenuItem
              key={item.id}
              id={item.id}
              href={item.href}
              textValue={item.label}
              className="flex cursor-default items-center rounded-md px-3 py-2 text-compact-regular text-text-primary outline-none focus:bg-surface-subtle"
            >
              {item.label}
            </MenuItem>
          ))}
        </Menu>
      </Popover>
    </MenuTrigger>
  );
}

// The page of a role list that waits for the organisation, or says it found nothing.
export function Waiting(props: { label: string; failed: boolean; onRetry: () => void }) {
  const { t } = useLingui();
  return props.failed ? (
    <>
      <Alert>{t`Something went wrong. Try again.`}</Alert>
      <Button onPress={props.onRetry}>{t`Try again`}</Button>
    </>
  ) : (
    <Progress label={props.label} />
  );
}

// The groups of the Roles page and the permissions of each (web spec §9f, D-820).
function usePermissionGroups(): { id: string; label: string; permissions: string[] }[] {
  const { t } = useLingui();
  return [
    {
      id: "organisation",
      label: t`Organisation settings and sign-in`,
      permissions: ["organisation.edit"],
    },
    { id: "members", label: t`Members and invites`, permissions: ["organisation.read"] },
    { id: "grants", label: t`Role grants`, permissions: ["role.bind", "role.edit"] },
    { id: "service-accounts", label: t`Service accounts`, permissions: ["serviceaccount.edit"] },
    { id: "projects", label: t`New projects`, permissions: ["project.create"] },
    {
      id: "landscapes",
      label: t`Landscape groups and enrolments`,
      permissions: ["landscapegroup.edit", "landscape.manage"],
    },
    { id: "keys", label: t`Signing keys`, permissions: ["key.edit"] },
    { id: "override", label: t`Override a failed gate`, permissions: ["gate.override"] },
    { id: "webhooks", label: t`Webhooks`, permissions: ["webhook.edit"] },
    {
      id: "project-settings",
      label: t`Project settings and landscape grants`,
      permissions: ["project.edit", "grant.request"],
    },
    { id: "rollouts", label: t`Rollout rules`, permissions: ["rollout.edit"] },
    {
      id: "delivery",
      label: t`Applications, values, releases, and promotions`,
      permissions: [
        "application.edit",
        "values.edit",
        "release.create",
        "promotion.start",
        "promotion.pause",
        "promotion.cancel",
      ],
    },
    {
      id: "read",
      label: t`Read everything`,
      permissions: ["project.read", "application.read", "landscape.read"],
    },
  ];
}

// The permissions of each built-in role as the matrix of frame P13, read-only (web spec §9f, D-820).
export function RolesPage() {
  const { t } = useLingui();
  const organisation = useOrganisation();
  const roleName = useRoleName();
  const groups = usePermissionGroups();
  const list = useQuery(
    RoleService.method.listRoles,
    { organisationId: organisation.id ?? "" },
    { enabled: organisation.id !== undefined },
  );
  const name = organisation.name ?? organisation.slug;
  const roles = list.data?.roles ?? [];

  return (
    <Page
      title={t`Roles`}
      breadcrumbs={[
        { label: name, href: `/${organisation.slug}` },
        { label: t`Settings`, href: `/${organisation.slug}/settings` },
        { label: t`Roles` },
      ]}
      section="settings"
    >
      {list.data === undefined ? (
        <Waiting
          label={t`Loading`}
          failed={list.error !== null}
          onRetry={() => void list.refetch()}
        />
      ) : roles.length === 0 ? (
        <EmptyState title={t`No roles`} />
      ) : (
        <Table
          label={t`Roles`}
          columns={[
            {
              id: "group",
              header: t`Permission`,
              share: 32,
              tone: "name",
              cell: (row) => row.label,
            },
            ...roles.map((info) => ({
              id: String(info.role),
              header: roleName(info.role),
              share: 13,
              labelWhenStacked: true,
              tone: "primary" as const,
              cell: (row: (typeof groups)[number]) =>
                !row.permissions.some((permission) => info.permissions.includes(permission))
                  ? "—"
                  : info.organisationOnly
                    ? t`Organisation`
                    : t`Own projects`,
            })),
          ]}
          rows={groups}
          rowKey={(row) => row.id}
        />
      )}
    </Page>
  );
}
