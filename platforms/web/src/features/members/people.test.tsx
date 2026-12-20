import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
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
const createdAt = new Date("2026-12-17T12:00:00Z");
const expiresAt = new Date("2026-12-24T12:00:00Z");

type Person = { accountId: string; name: string; email: string };
type StoredBinding = { id: string; accountId: string; role: Role; projectId: string };
type StoredProject = { id: string; name: string };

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
const barbara: Person = {
  accountId: "acc_01kcp5w0g0e8r9v2m4t6x8z0h8",
  name: "Barbara Liskov",
  email: "barbara@acme.example",
};
const vint: Person = {
  accountId: "acc_01kcp5w0g0e8r9v2m4t6x8z0j9",
  name: "Vint Cerf",
  email: "vint@acme.example",
};

const payments: StoredProject = { id: "prj_01kcp5w0g0e8r9v2m4t6x8z0p1", name: "Payments" };

// The resource segment of a project: the name as slug, then the base32 part of the ID (web spec §6).
function peoplePath(project: StoredProject): string {
  const name = project.name.toLowerCase().replace(/[^a-z0-9]+/g, "-");
  return `/acme/projects/${name}-${project.id.slice("prj_".length)}/settings/people`;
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

// The organisation Acme as its core holds it, with one project and `me` logged in.
type Acme = {
  me: Person;
  people: Person[];
  bindings: StoredBinding[];
  projects: StoredProject[];
  // The switch "Project owners may add people to their projects" (D-784).
  projectOwnersInvite: boolean;
  // How often GetMyAccess answered, so a test sees the page after its actions are known.
  accessAnswers: number;
};

let nextBinding = 1;

function bind(person: Person, role: Role, projectId = ""): StoredBinding {
  const id = `bnd_01kcp5w0g0e8r9v2m4t6x8z${String(nextBinding++).padStart(3, "0")}`;
  return { id, accountId: person.accountId, role, projectId };
}

function rolesOn(acme: Acme, accountId: string, projectId: string): StoredBinding[] {
  return acme.bindings.filter(
    (b) => b.accountId === accountId && (b.projectId === "" || b.projectId === projectId),
  );
}

function permissionsOn(acme: Acme, accountId: string, projectId: string): string[] {
  return [...new Set(rolesOn(acme, accountId, projectId).flatMap((b) => permissionsOf(b.role)))];
}

function readable(acme: Acme, projectId: string): boolean {
  return (
    acme.projects.some((p) => p.id === projectId) &&
    permissionsOn(acme, acme.me.accountId, projectId).includes("project.read")
  );
}

function projectMessage(project: StoredProject) {
  return {
    id: project.id,
    organisationId,
    name: project.name,
    description: "",
    createTime: timestampFromDate(createdAt),
    etag: `"1"`,
  };
}

function bindingMessage(acme: Acme, binding: StoredBinding, inherited = false) {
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
    inherited,
  };
}

function installation(acme: Acme): Transport {
  const me = acme.me;
  return createRouterTransport(({ service }) => {
    service(AuthService, {
      getSession: () => ({
        session: {
          accountId: me.accountId,
          accountKind: AccountKind.MEMBER,
          name: me.name,
          email: me.email,
          expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
          sudoExpireTime: timestampFromDate(new Date(Date.now() + 42 * 60 * 1000)),
        },
      }),
      logout: () => ({}),
    });
    service(MemberService, {
      listMyOrganisations: () => ({
        organisations: [{ id: organisationId, name: "Acme", slug: "acme" }],
      }),
      // The checks of member spec §4a and §6a, in their order.
      createInvite: (request) => {
        if (request.role === Role.ADMINISTRATOR && request.projectId !== "") {
          throw apiError(Code.InvalidArgument, "ADMINISTRATOR_ON_PROJECT");
        }
        const onOrganisation = permissionsOn(acme, me.accountId, "").includes("role.bind");
        const onProject = permissionsOn(acme, me.accountId, request.projectId).includes(
          "role.bind",
        );
        if (request.projectId === "" ? !onOrganisation : !onProject) {
          throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
        }
        if (request.projectId !== "" && !onOrganisation && !acme.projectOwnersInvite) {
          throw apiError(Code.PermissionDenied, "INVITE_NOT_ALLOWED");
        }
        const address = request.email.toLowerCase();
        const member = acme.people.find((p) => p.email === address);
        if (member && request.projectId === "") {
          throw apiError(Code.AlreadyExists, "MEMBER_ALREADY_MEMBER");
        }
        if (member) {
          if (
            acme.bindings.some(
              (b) => b.accountId === member.accountId && b.projectId === request.projectId,
            )
          ) {
            throw apiError(Code.AlreadyExists, "BINDING_EXISTS");
          }
          const binding = bind(member, request.role, request.projectId);
          acme.bindings.push(binding);
          return { result: { case: "binding", value: bindingMessage(acme, binding) } };
        }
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
      listInvites: () => ({ invites: [], nextPageToken: "", totalSize: 0 }),
    });
    service(RoleService, {
      listRoles: () => ({
        roles: builtInRoles.map((role) => ({
          role,
          permissions: permissionsOf(role),
          organisationOnly: role === Role.ADMINISTRATOR,
        })),
      }),
      getMyAccess: (request) => {
        if (request.projectId !== "" && !readable(acme, request.projectId)) {
          throw apiError(Code.NotFound, "NOT_FOUND");
        }
        const organisationBinding = acme.bindings.find(
          (b) => b.accountId === me.accountId && b.projectId === "",
        );
        const projectBinding = acme.bindings.find(
          (b) =>
            b.accountId === me.accountId &&
            request.projectId !== "" &&
            b.projectId === request.projectId,
        );
        const permissions = permissionsOn(acme, me.accountId, request.projectId);
        const bindsOnOrganisation = permissionsOn(acme, me.accountId, "").includes("role.bind");
        // access spec §9.1: on a project, role.bind there counts only while the switch is on.
        const canInvite =
          bindsOnOrganisation ||
          (request.projectId !== "" &&
            permissions.includes("role.bind") &&
            acme.projectOwnersInvite);
        acme.accessAnswers += 1;
        return {
          organisationRole: organisationBinding?.role ?? Role.UNSPECIFIED,
          projectRole: projectBinding?.role ?? Role.UNSPECIFIED,
          permissions,
          canInvite,
        };
      },
    });
    service(BindingService, {
      listBindings: (request) => {
        if (!readable(acme, request.projectId)) throw apiError(Code.NotFound, "NOT_FOUND");
        const own = acme.bindings
          .filter((b) => b.projectId === request.projectId)
          .map((b) => bindingMessage(acme, b));
        const inherited = request.includeInherited
          ? acme.bindings
              .filter((b) => b.projectId === "")
              .map((b) => bindingMessage(acme, b, true))
          : [];
        const all = [...own, ...inherited].sort((a, b) => a.name.localeCompare(b.name));
        return { bindings: all, nextPageToken: "", totalSize: all.length };
      },
    });
    service(ProjectService, {
      listProjects: () => {
        const projects = acme.projects.filter((p) => readable(acme, p.id)).map(projectMessage);
        return { projects, nextPageToken: "", totalSize: projects.length };
      },
      getProject: (request) => {
        if (request.organisationId !== organisationId) {
          throw apiError(Code.InvalidArgument, "INVALID_REQUEST");
        }
        const found = acme.projects.find((p) => p.id === request.projectId);
        if (!found || !readable(acme, found.id)) throw apiError(Code.NotFound, "NOT_FOUND");
        return { project: projectMessage(found) };
      },
      getLandingProject: () => {
        const found = acme.projects.find((p) => readable(acme, p.id));
        return found ? { project: projectMessage(found) } : {};
      },
      markProjectVisited: () => ({}),
    });
    service(OrganisationSettingsService, {
      getOrganisationSettings: () => {
        if (!permissionsOn(acme, me.accountId, "").includes("organisation.read")) {
          throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
        }
        return {
          settings: {
            organisationId,
            projectOwnersInvite: acme.projectOwnersInvite,
            etag: `"1"`,
          },
        };
      },
    });
  });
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

afterEach(() => {
  close();
  localStorage.clear();
  sessionStorage.clear();
});

// A disabled choice stays in the picker, so a person sees it (web spec §9g).
function isDisabled(choice: HTMLElement): boolean {
  return (
    (choice as HTMLInputElement).disabled === true ||
    choice.getAttribute("aria-disabled") === "true" ||
    choice.closest("[data-disabled]") !== null
  );
}

// The text that stands beside a choice besides its name: its description, or the rest of its row.
function reasonBeside(choice: HTMLElement, name: string): string {
  const described = textOfIds(choice.getAttribute("aria-describedby"));
  const container = choice.closest("label") ?? choice;
  const rest = (container.textContent ?? "").replace(name, "").trim();
  return `${described} ${rest}`.trim();
}

function acmeWith(me: Person, bindings: StoredBinding[], projectOwnersInvite = false): Acme {
  return {
    me,
    people: [ada, grace, barbara, vint],
    bindings,
    projects: [payments],
    projectOwnersInvite,
    accessAnswers: 0,
  };
}

// The page after GetMyAccess answered, so an action that stays hidden is hidden by access.
async function accessKnown(acme: Acme): Promise<void> {
  await eventually(() => expect(acme.accessAnswers).toBeGreaterThan(0));
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 10));
  });
}

function breadcrumbs(): string[] {
  return Array.from(document.querySelectorAll('[aria-label="Breadcrumbs"] li'), (crumb) =>
    (crumb.textContent ?? "").trim(),
  );
}

// The rows of People that name a person.
function peopleRows(): HTMLElement[] {
  return rows().filter((candidate) =>
    [ada, grace, barbara, vint].some((person) =>
      (candidate.textContent ?? "").includes(person.name),
    ),
  );
}

describe("the role picker", () => {
  it("shows a Project owner Administrator as disabled, with its reason", async () => {
    const acme = acmeWith(
      barbara,
      [bind(ada, Role.ADMINISTRATOR), bind(barbara, Role.PROJECT_OWNER, payments.id)],
      true,
    );
    open(peoplePath(payments), installation(acme));
    const invite = await openInviteDialog();
    if (roleChoices(invite).length === 0) {
      const opener = actions(invite).find((candidate) => /role/i.test(accessibleName(candidate)));
      if (opener) act(() => opener.click());
    }

    await eventually(() => roleChoice(document, "Administrator"));
    const administrator = roleChoice(document, "Administrator");
    expect(isDisabled(administrator)).toBe(true);
    expect(reasonBeside(administrator, "Administrator")).not.toBe("");
    expect(isDisabled(roleChoice(document, "Developer"))).toBe(false);
  });
});

describe("People of a project", () => {
  it("shows a Viewer no action that changes people", async () => {
    const acme = acmeWith(
      vint,
      [
        bind(ada, Role.ADMINISTRATOR),
        bind(grace, Role.DEVELOPER, payments.id),
        bind(vint, Role.VIEWER, payments.id),
      ],
      true,
    );
    open(peoplePath(payments), installation(acme));

    await eventually(() => expect(findRow("Grace Hopper")).toBeDefined());
    await accessKnown(acme);
    expect(findAction("Invite")).toBeUndefined();
    for (const personRow of peopleRows()) {
      expect(actions(personRow).map(accessibleName)).toEqual([]);
    }
  });

  it("shows a Project owner no Invite while the organisation keeps project owners from inviting", async () => {
    const acme = acmeWith(
      barbara,
      [
        bind(ada, Role.ADMINISTRATOR),
        bind(barbara, Role.PROJECT_OWNER, payments.id),
        bind(grace, Role.DEVELOPER, payments.id),
      ],
      false,
    );
    open(peoplePath(payments), installation(acme));

    await eventually(() => expect(findRow("Grace Hopper")).toBeDefined());
    await accessKnown(acme);
    expect(findAction("Invite")).toBeUndefined();
  });

  it("shows a Project owner no role change or removal while the organisation keeps project owners from adding people", async () => {
    const acme = acmeWith(
      barbara,
      [
        bind(ada, Role.ADMINISTRATOR),
        bind(barbara, Role.PROJECT_OWNER, payments.id),
        bind(grace, Role.DEVELOPER, payments.id),
      ],
      false,
    );
    open(peoplePath(payments), installation(acme));

    await eventually(() => expect(findRow("Grace Hopper")).toBeDefined());
    await accessKnown(acme);
    for (const personRow of peopleRows()) {
      expect(actions(personRow).map(accessibleName)).toEqual([]);
    }
  });

  it("names the project in the breadcrumbs of People", async () => {
    const acme = acmeWith(ada, [bind(ada, Role.ADMINISTRATOR)]);
    open(peoplePath(payments), installation(acme));

    await eventually(() =>
      expect(breadcrumbs()).toEqual(["Acme", "Payments", "Settings", "People"]),
    );
  });

  it("shows a member whom an Administrator invites to the project in People at once, and no link", async () => {
    const acme = acmeWith(ada, [bind(ada, Role.ADMINISTRATOR)]);
    open(peoplePath(payments), installation(acme));
    const invite = await openInviteDialog();
    type(addressField(invite), "grace@acme.example");
    await pickRole(invite, "Developer");
    submit(addressField(invite));

    await eventually(() => expect(findRow("Grace Hopper")).toBeDefined());
    expect(findRow("Grace Hopper")?.textContent).toContain("Developer");
    expect(pageText()).not.toContain("/invite#");
    expect(findAction("Copy link")).toBeUndefined();
  });
});
