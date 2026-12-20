import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
  Code,
  ConnectError,
  createClient,
  createRouterTransport,
  type Transport,
} from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { BindingService } from "kden-api/konfidence/access/v1alpha1/binding_service_pb";
import { Role, RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { OrganisationSettingsService } from "kden-api/konfidence/organisation/v1alpha1/organisation_settings_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { act, StrictMode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it } from "vitest";
import { App } from "../../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const organisationId = "org_01kcp5w0g0e8r9v2m4t6x8z0a1";
const expiresAt = new Date("2026-12-24T12:00:00Z");
// The authenticator app of the person at the keyboard shows this code now.
const currentCode = "424242";

type Person = { accountId: string; name: string; email: string };
type StoredBinding = { id: string; accountId: string; role: Role; projectId: string };
type StoredInvite = { id: string; email: string; role: Role; projectId: string };

const ada: Person = {
  accountId: "acc_01kcp5w0g0e8r9v2m4t6x8z0f6",
  name: "Ada Lovelace",
  email: "ada@acme.example",
};
const grace: Person = {
  accountId: "acc_01kcp5w0g0e8r9v2m4t6x8z0g7",
  name: "Grace Hopper",
  email: "grace@acme.example",
};

// The resource segment of a member: the name as slug, then the base32 part of the ID (web spec §6).
function segmentOf(person: Person): string {
  const name = person.name.toLowerCase().replace(/[^a-z0-9]+/g, "-");
  return `${name}-${person.accountId.slice("acc_".length)}`;
}

const readProject = ["project.read", "application.read", "landscape.read"];
const changeApplications = [
  "application.edit",
  "values.edit",
  "release.create",
  "promotion.start",
  "promotion.pause",
  "promotion.cancel",
];
const onlyOnOrganisation = [
  "organisation.read",
  "organisation.edit",
  "webhook.edit",
  "role.edit",
  "serviceaccount.edit",
  "project.create",
  "landscapegroup.edit",
  "landscape.manage",
  "key.edit",
  "gate.override",
];

// The built-in roles in the order of every list of roles (access spec §6).
const builtInRoles = [
  Role.ADMINISTRATOR,
  Role.PROJECT_OWNER,
  Role.PRODUCT_MANAGER,
  Role.DEVELOPER,
  Role.VIEWER,
];

function permissionsOf(role: Role): string[] {
  switch (role) {
    case Role.ADMINISTRATOR:
      return [
        ...onlyOnOrganisation,
        "role.bind",
        ...readProject,
        "project.edit",
        "grant.request",
        ...changeApplications,
        "rollout.edit",
      ];
    case Role.PROJECT_OWNER:
      return [
        "role.bind",
        ...readProject,
        "project.edit",
        "grant.request",
        ...changeApplications,
        "rollout.edit",
      ];
    case Role.PRODUCT_MANAGER:
      return [...readProject, ...changeApplications, "rollout.edit"];
    case Role.DEVELOPER:
      return [...readProject, ...changeApplications];
    case Role.VIEWER:
      return [...readProject];
    default:
      return [];
  }
}

function apiError(code: Code, reason: string): ConnectError {
  return new ConnectError(reason, code, undefined, [
    { desc: ErrorInfoSchema, value: { reason, domain: "konfidence.cloud" } },
  ]);
}

// The organisation Acme as its core holds it, with Ada logged in. The state is open to the test,
// as a database would be, but each test reads its outcome through the API or the page.
type Acme = {
  people: Person[];
  bindings: StoredBinding[];
  invites: StoredInvite[];
  // Ada's session confirmed her second factor recently (access spec §4.2).
  sudo: boolean;
};

function acmeWith(people: Person[], bindings: StoredBinding[], sudo = false): Acme {
  return { people: [...people], bindings: [...bindings], invites: [], sudo };
}

function organisationRoleOf(acme: Acme, accountId: string): Role {
  return (
    acme.bindings.find((b) => b.accountId === accountId && b.projectId === "")?.role ??
    Role.UNSPECIFIED
  );
}

function bindingMessage(acme: Acme, binding: StoredBinding) {
  const person = acme.people.find((p) => p.accountId === binding.accountId);
  return {
    id: binding.id,
    accountId: binding.accountId,
    name: person?.name ?? "",
    email: person?.email ?? "",
    role: binding.role,
    organisationId,
    projectId: binding.projectId,
    etag: `"1"`,
  };
}

function memberMessage(acme: Acme, person: Person) {
  return {
    accountId: person.accountId,
    name: person.name,
    email: person.email,
    organisationRole: organisationRoleOf(acme, person.accountId),
    projectCount: 0,
  };
}

// A page token binds the request it came from (public API spec §7). A token of another filter or
// page size ends in invalid_argument.
function pageToken(offset: number, filter: string, size: number): string {
  return btoa(JSON.stringify({ offset, filter, size }));
}

function offsetOf(token: string, filter: string, size: number): number {
  if (token === "") return 0;
  const parsed = JSON.parse(atob(token)) as { offset: number; filter: string; size: number };
  if (parsed.filter !== filter || parsed.size !== size) {
    throw apiError(Code.InvalidArgument, "INVALID_REQUEST");
  }
  return parsed.offset;
}

function installation(acme: Acme): Transport {
  const me = ada;
  return createRouterTransport(({ service }) => {
    service(AuthService, {
      getSession: () => ({
        session: {
          accountId: me.accountId,
          accountKind: AccountKind.MEMBER,
          name: me.name,
          email: me.email,
          expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
          ...(acme.sudo
            ? { sudoExpireTime: timestampFromDate(new Date(Date.now() + 42 * 60 * 1000)) }
            : {}),
        },
      }),
      // Ada has no passkey, so only her authenticator code confirms her (issuer spec §7.1).
      beginSudo: () => ({ requestOptionsJson: "", codeAllowed: true, challengeId: "" }),
      finishSudo: (request) => {
        if (request.proof.case !== "code" || request.proof.value !== currentCode) {
          throw apiError(Code.InvalidArgument, "SUDO_FAILED");
        }
        acme.sudo = true;
        return {
          session: {
            accountId: me.accountId,
            accountKind: AccountKind.MEMBER,
            name: me.name,
            email: me.email,
            expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
            sudoExpireTime: timestampFromDate(new Date(Date.now() + 60 * 60 * 1000)),
          },
        };
      },
      endSudo: () => {
        acme.sudo = false;
        return {};
      },
      logout: () => ({}),
    });
    service(MemberService, {
      listMyOrganisations: () => ({
        organisations: [{ id: organisationId, name: "Acme", slug: "acme" }],
      }),
      listMembers: (request) => {
        const size = Math.min(request.pageSize > 0 ? request.pageSize : 50, 1000);
        const offset = offsetOf(request.pageToken, request.filter, size);
        const sorted = [...acme.people].sort((a, b) => a.name.localeCompare(b.name));
        const page = sorted.slice(offset, offset + size);
        const next =
          offset + size < sorted.length ? pageToken(offset + size, request.filter, size) : "";
        return {
          members: page.map((person) => memberMessage(acme, person)),
          nextPageToken: next,
          totalSize: sorted.length,
        };
      },
      getMember: (request) => {
        const person = acme.people.find((p) => p.accountId === request.accountId);
        if (!person) throw apiError(Code.NotFound, "NOT_FOUND");
        return {
          member: memberMessage(acme, person),
          bindings: acme.bindings
            .filter((b) => b.accountId === person.accountId)
            .map((b) => bindingMessage(acme, b)),
          sessions: [],
          resettable: true,
        };
      },
      // The order of member spec §6b: the caller, sudo mode, then the last Administrator.
      removeMember: (request) => {
        if (request.accountId === me.accountId) {
          throw apiError(Code.FailedPrecondition, "MEMBER_SELF");
        }
        if (!acme.sudo) throw apiError(Code.FailedPrecondition, "SUDO_REQUIRED");
        if (!acme.people.some((p) => p.accountId === request.accountId)) {
          throw apiError(Code.NotFound, "NOT_FOUND");
        }
        acme.people = acme.people.filter((p) => p.accountId !== request.accountId);
        acme.bindings = acme.bindings.filter((b) => b.accountId !== request.accountId);
        return {};
      },
      // The order of member spec §6a: Administrator on a project, sudo mode for Administrator,
      // then the membership of the address.
      createInvite: (request) => {
        if (request.role === Role.ADMINISTRATOR && request.projectId !== "") {
          throw apiError(Code.InvalidArgument, "ADMINISTRATOR_ON_PROJECT");
        }
        if (request.role === Role.ADMINISTRATOR && !acme.sudo) {
          throw apiError(Code.FailedPrecondition, "SUDO_REQUIRED");
        }
        const address = request.email.toLowerCase();
        if (acme.people.some((p) => p.email === address) && request.projectId === "") {
          throw apiError(Code.AlreadyExists, "MEMBER_ALREADY_MEMBER");
        }
        const invite: StoredInvite = {
          id: "inv_01kcp5w0g0e8r9v2m4t6x8z0k9",
          email: address,
          role: request.role,
          projectId: request.projectId,
        };
        acme.invites.push(invite);
        return {
          result: {
            case: "inviteLink",
            value: {
              url: `https://konfidence.example.com/invite#${"i".repeat(43)}`,
              email: address,
              expireTime: timestampFromDate(expiresAt),
            },
          },
        };
      },
      listInvites: () => ({
        invites: acme.invites.map((invite) => ({
          id: invite.id,
          email: invite.email,
          role: invite.role,
          projectId: invite.projectId,
          inviterName: me.name,
          expireTime: timestampFromDate(expiresAt),
        })),
        nextPageToken: "",
        totalSize: acme.invites.length,
      }),
    });
    service(RoleService, {
      listRoles: () => ({
        roles: builtInRoles.map((role) => ({
          role,
          permissions: permissionsOf(role),
          organisationOnly: role === Role.ADMINISTRATOR,
        })),
      }),
      // Acme has no project in these tests, so only the organisation counts.
      getMyAccess: (request) => {
        if (request.projectId !== "") throw apiError(Code.NotFound, "NOT_FOUND");
        const role = organisationRoleOf(acme, me.accountId);
        const permissions = permissionsOf(role);
        return {
          organisationRole: role,
          permissions,
          canInvite: permissions.includes("role.bind"),
        };
      },
    });
    service(BindingService, {
      listBindings: () => {
        throw apiError(Code.NotFound, "NOT_FOUND");
      },
    });
    service(ProjectService, {
      listProjects: () => ({ projects: [], nextPageToken: "", totalSize: 0 }),
      getLandingProject: () => ({}),
      getProject: () => {
        throw apiError(Code.NotFound, "NOT_FOUND");
      },
    });
    service(OrganisationSettingsService, {
      getOrganisationSettings: () => ({
        settings: { organisationId, projectOwnersInvite: false, etag: `"1"` },
      }),
    });
  });
}

// What the core answers to any client, such as kden or Terraform, about the members of Acme.
async function memberAddresses(transport: Transport): Promise<string[]> {
  const members = createClient(MemberService, transport);
  const response = await members.listMembers({ organisationId, pageSize: 1000 });
  return response.members.map((member) => member.email);
}

async function inviteAddresses(transport: Transport): Promise<string[]> {
  const members = createClient(MemberService, transport);
  const response = await members.listInvites({ organisationId, pageSize: 1000 });
  return response.invites.map((invite) => invite.email);
}

let root: Root | undefined;

function render(transport: Transport, history: RouterHistory): void {
  const container = document.createElement("div");
  document.body.append(container);
  act(() => {
    root = createRoot(container);
    // Strict Mode, as main.tsx has it.
    root.render(
      <StrictMode>
        <App transport={transport} history={history} />
      </StrictMode>,
    );
  });
}

function close(): void {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
}

function open(url: string, transport: Transport): RouterHistory {
  const history = createMemoryHistory({ initialEntries: [url] });
  render(transport, history);
  return history;
}

async function eventually(check: () => unknown, timeoutMs = 3000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    try {
      await check();
      return;
    } catch (err) {
      if (Date.now() > deadline) throw err;
    }
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 10));
    });
  }
}

function pageText(): string {
  return document.body.textContent ?? "";
}

function textOfIds(ids: string | null): string {
  return (ids ?? "")
    .split(/\s+/)
    .filter(Boolean)
    .map((id) => document.getElementById(id)?.textContent ?? "")
    .join(" ")
    .trim();
}

function accessibleName(element: HTMLElement): string {
  const labelledBy = textOfIds(element.getAttribute("aria-labelledby"));
  if (labelledBy) return labelledBy;
  const label = element.getAttribute("aria-label");
  if (label) return label.trim();
  const labels = (element as HTMLInputElement).labels;
  if (labels && labels.length > 0) return (labels[0].textContent ?? "").trim();
  return (element.textContent ?? "").trim();
}

function actions(within: ParentNode = document): HTMLElement[] {
  return Array.from(
    within.querySelectorAll<HTMLElement>('button, a, [role="button"], [role="link"]'),
  ).filter((candidate) => candidate.closest('[role="menu"]') === null);
}

// An action is a button or a link, because a person presses both alike.
function findAction(name: string, within: ParentNode = document): HTMLElement | undefined {
  return actions(within).find((candidate) => accessibleName(candidate) === name);
}

function action(name: string, within: ParentNode = document): HTMLElement {
  const found = findAction(name, within);
  if (!found) throw new Error(`no button or link named ${name}`);
  return found;
}

function dialogs(): HTMLElement[] {
  return Array.from(
    document.querySelectorAll<HTMLElement>('[role="dialog"], [role="alertdialog"]'),
  );
}

function findDialog(title: string): HTMLElement | undefined {
  // The innermost dialog that holds the title, because a dialog may open above another one.
  return dialogs()
    .filter((dialog) => (dialog.textContent ?? "").includes(title))
    .sort((a, b) => a.querySelectorAll("*").length - b.querySelectorAll("*").length)[0];
}

function dialog(title: string): HTMLElement {
  const found = findDialog(title);
  if (!found) throw new Error(`no dialog with ${title}`);
  return found;
}

function textInputs(within: ParentNode): HTMLInputElement[] {
  return Array.from(within.querySelectorAll<HTMLInputElement>("input")).filter((input) =>
    ["text", "email", "tel", ""].includes(input.getAttribute("type") ?? ""),
  );
}

// The address field of a form, by its type or its label.
function addressField(within: ParentNode = document): HTMLInputElement {
  const inputs = textInputs(within);
  const found =
    inputs.find((input) => input.type === "email") ??
    inputs.find((input) => /e-mail|address/i.test(accessibleName(input)));
  if (!found) throw new Error("no address field");
  return found;
}

function rows(): HTMLElement[] {
  return Array.from(document.querySelectorAll<HTMLElement>('tbody tr, [role="row"]')).filter(
    (candidate) => candidate.querySelector('th, [role="columnheader"]') === null,
  );
}

function findRow(name: string): HTMLElement | undefined {
  return rows().find((candidate) => (candidate.textContent ?? "").includes(name));
}

// React tracks the value of an input itself, so the value goes through the native setter
// before the input event, as a browser does when a person types.
function type(input: HTMLInputElement, value: string): void {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set;
  act(() => {
    setter?.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

// A person sends a form with its submit button, or with Enter in a field.
function submit(field: HTMLInputElement): void {
  const form = field.form;
  if (!form) throw new Error("the field sits in no form");
  const button = form.querySelector<HTMLButtonElement>('button[type="submit"]');
  act(() => (button ? button.click() : form.requestSubmit()));
}

// A role picker lists radios or options, or opens them from a button.
const choiceSelector =
  'input[type="radio"], [role="radio"], [role="option"], [role="menuitemradio"]';

function roleChoices(within: ParentNode): HTMLElement[] {
  return Array.from(within.querySelectorAll<HTMLElement>(choiceSelector));
}

function roleChoice(within: ParentNode, name: string): HTMLElement {
  const found = roleChoices(within).find((choice) => accessibleName(choice).startsWith(name));
  if (!found) throw new Error(`no role ${name} to pick`);
  return found;
}

async function pickRole(within: HTMLElement, name: string): Promise<void> {
  if (roleChoices(within).length === 0) {
    const opener = actions(within).find((candidate) => /role/i.test(accessibleName(candidate)));
    if (opener) act(() => opener.click());
  }
  await eventually(() => roleChoice(document, name));
  act(() => roleChoice(document, name).click());
}

async function openInviteDialog(): Promise<HTMLElement> {
  await eventually(() => action("Invite"));
  act(() => action("Invite").click());
  await eventually(() => addressField(dialogs().at(-1) ?? document));
  return dialogs().at(-1) ?? document.body;
}

// A protected action may ask once whether the person means it, before the core sees the call.
async function confirmIfAsked(name: string): Promise<void> {
  await eventually(() => {
    if (findDialog("Confirm it's you")) return;
    const asking = dialogs().find((candidate) => findAction(name, candidate) !== undefined);
    if (!asking) throw new Error("neither a question nor Confirm it's you");
    act(() => action(name, asking).click());
    if (!findDialog("Confirm it's you")) throw new Error("no Confirm it's you yet");
  });
}

afterEach(() => {
  close();
  localStorage.clear();
  sessionStorage.clear();
});

describe("removing a member", () => {
  it("asks an Administrator outside sudo mode to confirm it's them, and removes the member after the code without a second click", async () => {
    const acme = acmeWith(
      [ada, grace],
      [
        {
          id: "bnd_01kcp5w0g0e8r9v2m4t6x8z0b1",
          accountId: ada.accountId,
          role: Role.ADMINISTRATOR,
          projectId: "",
        },
        {
          id: "bnd_01kcp5w0g0e8r9v2m4t6x8z0b2",
          accountId: grace.accountId,
          role: Role.DEVELOPER,
          projectId: "",
        },
      ],
    );
    const transport = installation(acme);
    open(`/acme/settings/members/${segmentOf(grace)}`, transport);
    await eventually(() => expect(pageText()).toContain("grace@acme.example"));
    await eventually(() => action("Remove"));
    act(() => action("Remove").click());
    await confirmIfAsked("Remove");

    const confirm = dialog("Confirm it's you");
    expect(await memberAddresses(transport)).toContain("grace@acme.example");
    const code = textInputs(confirm)[0];
    type(code, currentCode);
    submit(code);

    await eventually(() => expect(findDialog("Confirm it's you")).toBeUndefined());
    await eventually(async () =>
      expect(await memberAddresses(transport)).not.toContain("grace@acme.example"),
    );
    close();
    open("/acme/settings/members", transport);
    await eventually(() => expect(findRow("Ada Lovelace")).toBeDefined());
    expect(findRow("Grace Hopper")).toBeUndefined();
  });
});

describe("closing the dialog Confirm it's you", () => {
  it("saves nothing and keeps what the person typed", async () => {
    const acme = acmeWith(
      [ada],
      [
        {
          id: "bnd_01kcp5w0g0e8r9v2m4t6x8z0b1",
          accountId: ada.accountId,
          role: Role.ADMINISTRATOR,
          projectId: "",
        },
      ],
    );
    const transport = installation(acme);
    open("/acme/settings/members", transport);
    const invite = await openInviteDialog();
    type(addressField(invite), "linus@acme.example");
    await pickRole(invite, "Administrator");
    submit(addressField(invite));

    await eventually(() => dialog("Confirm it's you"));
    const confirm = dialog("Confirm it's you");
    const cancel = findAction("Cancel", confirm) ?? action("Close", confirm);
    act(() => cancel.click());

    await eventually(() => expect(findDialog("Confirm it's you")).toBeUndefined());
    expect(addressField(dialogs().at(-1) ?? document).value).toBe("linus@acme.example");
    expect(pageText()).not.toContain("/invite#");
    expect(await inviteAddresses(transport)).toEqual([]);
  });
});

describe("inviting a person to the organisation", () => {
  it("tells an Administrator who invites an address of a member Already a member at the address field", async () => {
    const acme = acmeWith(
      [ada, grace],
      [
        {
          id: "bnd_01kcp5w0g0e8r9v2m4t6x8z0b1",
          accountId: ada.accountId,
          role: Role.ADMINISTRATOR,
          projectId: "",
        },
        {
          id: "bnd_01kcp5w0g0e8r9v2m4t6x8z0b2",
          accountId: grace.accountId,
          role: Role.DEVELOPER,
          projectId: "",
        },
      ],
    );
    open("/acme/settings/members", installation(acme));
    const invite = await openInviteDialog();
    type(addressField(invite), "grace@acme.example");
    await pickRole(invite, "Developer");
    submit(addressField(invite));

    await eventually(() =>
      expect(textOfIds(addressField(invite).getAttribute("aria-describedby"))).toContain(
        "Already a member",
      ),
    );
    expect(addressField(invite).value).toBe("grace@acme.example");
  });
});

describe("the table of members", () => {
  it("shows the first page again with 1–25 of 132 when a person pages back", async () => {
    // Ada and 131 more make 132 members. Ada sorts first, so the first page ends with member 024.
    const others: Person[] = Array.from({ length: 131 }, (_, index) => {
      const number = String(index + 1).padStart(3, "0");
      return {
        accountId: `acc_01kcp5w0g0e8r9v2m4t6x8z${number}`,
        name: `Member ${number}`,
        email: `member${number}@acme.example`,
      };
    });
    const acme = acmeWith(
      [ada, ...others],
      [
        {
          id: "bnd_01kcp5w0g0e8r9v2m4t6x8z0b1",
          accountId: ada.accountId,
          role: Role.ADMINISTRATOR,
          projectId: "",
        },
      ],
    );
    open("/acme/settings/members", installation(acme));
    await eventually(() => expect(pageText()).toContain("1–25 of 132"));
    expect(findRow("Member 024")).toBeDefined();
    expect(findRow("Member 025")).toBeUndefined();

    act(() => action("Next").click());
    await eventually(() => expect(pageText()).toContain("26–50 of 132"));
    expect(findRow("Member 025")).toBeDefined();

    act(() => action("Previous").click());
    await eventually(() => expect(pageText()).toContain("1–25 of 132"));
    expect(findRow("Ada Lovelace")).toBeDefined();
    expect(findRow("Member 024")).toBeDefined();
    expect(findRow("Member 025")).toBeUndefined();
  });
});

describe("the own member page", () => {
  it("offers the last Administrator no remove, and links to the account settings", async () => {
    const acme = acmeWith(
      [ada, grace],
      [
        {
          id: "bnd_01kcp5w0g0e8r9v2m4t6x8z0b1",
          accountId: ada.accountId,
          role: Role.ADMINISTRATOR,
          projectId: "",
        },
        {
          id: "bnd_01kcp5w0g0e8r9v2m4t6x8z0b2",
          accountId: grace.accountId,
          role: Role.DEVELOPER,
          projectId: "",
        },
      ],
    );
    open(`/acme/settings/members/${segmentOf(ada)}`, installation(acme));

    await eventually(() =>
      expect(
        actions().some((candidate) => candidate.getAttribute("href") === "/account/overview"),
      ).toBe(true),
    );
    expect(pageText()).toContain("ada@acme.example");
    expect(findAction("Remove")).toBeUndefined();
  });
});
