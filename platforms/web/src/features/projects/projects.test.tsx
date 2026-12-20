import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { ApplicationService } from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it } from "vitest";
import { App } from "../../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// The core names the reason of a failure in an ErrorInfo (public API spec §10).
function apiError(code: Code, reason: string): ConnectError {
  return new ConnectError(reason, code, undefined, [
    { desc: ErrorInfoSchema, value: { reason, domain: "konfidence.cloud" } },
  ]);
}

type MyOrganisation = { id: string; name: string; slug: string };

const acme: MyOrganisation = { id: "org_01kcp5w0g0e8r9v2m4t6x8z0a1", name: "Acme", slug: "acme" };
const globex: MyOrganisation = {
  id: "org_01kcp5w0g0e8r9v2m4t6x8z0b2",
  name: "Globex",
  slug: "globex",
};

type StoredProject = {
  id: string;
  organisationId: string;
  name: string;
  description: string;
  version: number;
};

const checkoutId = "prj_01kcp5w0g0e8r9v2m4t6x8z0p1";
const globexBillingId = "prj_01kcp5w0g0e8r9v2m4t6x8z0q2";

function checkoutApi(): StoredProject {
  return {
    id: checkoutId,
    organisationId: acme.id,
    name: "Checkout API",
    description: "Payments of the web shop",
    version: 3,
  };
}

function globexBilling(): StoredProject {
  return {
    id: globexBillingId,
    organisationId: globex.id,
    name: "Globex Billing",
    description: "Invoices of Globex",
    version: 1,
  };
}

// The permissions of the built-in roles (access spec §6).
const administrator = [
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
  "role.bind",
  "project.read",
  "application.read",
  "landscape.read",
  "project.edit",
  "grant.request",
  "application.edit",
  "values.edit",
  "release.create",
  "promotion.start",
  "promotion.pause",
  "promotion.cancel",
  "rollout.edit",
];
const projectOwner = [
  "role.bind",
  "project.read",
  "application.read",
  "landscape.read",
  "project.edit",
  "grant.request",
  "application.edit",
  "values.edit",
  "release.create",
  "promotion.start",
  "promotion.pause",
  "promotion.cancel",
  "rollout.edit",
];
const developer = [
  "project.read",
  "application.read",
  "landscape.read",
  "application.edit",
  "values.edit",
  "release.create",
  "promotion.start",
  "promotion.pause",
  "promotion.cancel",
];

// A member of Acme. An Administrator holds their role on the organisation; anyone else holds
// `onProjects` on each project of `projects`.
type Person =
  { role: "administrator" } | { role: "project"; onProjects: string[]; projects: string[] };

type Installation = {
  transport: Transport;
  projects: StoredProject[];
  // Resolves the answer of every read of one project, so a test sees the page before it.
  answerProjectReads: () => void;
};

function installation(
  person: Person,
  stored: StoredProject[],
  options: { holdProjectReads?: boolean; someoneElseSaves?: boolean } = {},
): Installation {
  const projects = [...stored];
  let answerProjectReads = () => {};
  const projectReadsAnswered = options.holdProjectReads
    ? new Promise<void>((resolve) => {
        answerProjectReads = resolve;
      })
    : Promise.resolve();

  const reads = (project: StoredProject) =>
    project.organisationId === acme.id &&
    (person.role === "administrator" || person.projects.includes(project.id));
  const organisationPermissions = () => (person.role === "administrator" ? administrator : []);
  const projectPermissions = () =>
    person.role === "administrator" ? administrator : person.onProjects;
  const message = (project: StoredProject) => ({
    id: project.id,
    organisationId: project.organisationId,
    name: project.name,
    description: project.description,
    etag: String(project.version),
  });
  // A project of another organisation, or one the person cannot read, is missing (access spec §8).
  const readable = (organisationId: string, id: string) => {
    const found = projects.find((project) => project.id === id);
    if (!found || organisationId !== acme.id || !reads(found)) {
      throw apiError(Code.NotFound, "NOT_FOUND");
    }
    return found;
  };
  const listed = () =>
    projects.filter(reads).sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));

  const transport = createRouterTransport(({ service }) => {
    service(SetupService, {
      getSetupState: () => {
        throw apiError(Code.NotFound, "SETUP_CLOSED");
      },
    });
    service(AuthService, {
      getSession: () => ({
        session: {
          accountId: "acc_01kcp5w0g0e8r9v2m4t6x8z0f6",
          accountKind: AccountKind.MEMBER,
          name: "Ada Lovelace",
          email: "ada@acme.example",
          expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
        },
      }),
      logout: () => ({}),
    });
    service(MemberService, {
      listMyOrganisations: () => ({ organisations: [acme] }),
    });
    service(OrganisationService, {
      listOrganisations: () => {
        throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
      },
      getOrganisationBySlug: () => {
        throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
      },
    });
    service(RoleService, {
      getMyAccess: (request) => {
        if (request.organisationId !== acme.id) throw apiError(Code.NotFound, "NOT_FOUND");
        if (request.projectId === "") {
          return {
            permissions: organisationPermissions(),
            canInvite: person.role === "administrator",
          };
        }
        readable(request.organisationId, request.projectId);
        return {
          permissions: projectPermissions(),
          canInvite: projectPermissions().includes("role.bind"),
        };
      },
    });
    service(ApplicationService, {
      listApplications: () => ({}),
    });
    service(ProjectService, {
      listProjects: (request) => {
        if (request.organisationId !== acme.id) throw apiError(Code.NotFound, "NOT_FOUND");
        const all = listed();
        return { projects: all.slice(0, 50).map(message), totalSize: all.length };
      },
      getProject: async (request) => {
        await projectReadsAnswered;
        return { project: message(readable(request.organisationId, request.projectId)) };
      },
      getLandingProject: (request) => {
        if (request.organisationId !== acme.id) throw apiError(Code.NotFound, "NOT_FOUND");
        const first = listed()[0];
        return first ? { project: message(first) } : {};
      },
      markProjectVisited: (request) => {
        readable(request.organisationId, request.projectId);
        return {};
      },
      createProject: (request) => {
        if (!organisationPermissions().includes("project.create")) {
          throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
        }
        const created: StoredProject = {
          id: checkoutId,
          organisationId: request.organisationId,
          name: request.project?.name ?? "",
          description: request.project?.description ?? "",
          version: 1,
        };
        projects.push(created);
        return { project: message(created) };
      },
      updateProject: (request) => {
        const found = readable(acme.id, request.project?.id ?? "");
        // Someone else saved since the read, so the etag of the page names an older version.
        if (options.someoneElseSaves || request.project?.etag !== String(found.version)) {
          throw apiError(Code.Aborted, "STALE_ETAG");
        }
        for (const path of request.updateMask?.paths ?? []) {
          if (path === "name") found.name = request.project?.name ?? found.name;
          if (path === "description") found.description = request.project?.description ?? "";
        }
        found.version += 1;
        return { project: message(found) };
      },
    });
  });

  return { transport, projects, answerProjectReads: () => answerProjectReads() };
}

let root: Root | undefined;

function open(url: string, transport: Transport): RouterHistory {
  const history = createMemoryHistory({ initialEntries: [url] });
  const container = document.createElement("div");
  document.body.append(container);
  act(() => {
    root = createRoot(container);
    root.render(<App transport={transport} history={history} />);
  });
  return history;
}

function close(): void {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
}

async function eventually(check: () => void, timeoutMs = 3000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    try {
      check();
      return;
    } catch (err) {
      if (Date.now() > deadline) throw err;
    }
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 10));
    });
  }
}

async function wait(ms: number): Promise<void> {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, ms));
  });
}

function pageText(): string {
  return document.body.textContent ?? "";
}

function mainHeading(): string | undefined {
  const heading = document.querySelector('h1, [role="heading"][aria-level="1"]');
  return heading?.textContent?.trim();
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

// A name or a description may be a single line or a text area.
function field(name: string): HTMLInputElement | HTMLTextAreaElement {
  const found = Array.from(
    document.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>("input, textarea"),
  ).find((input) => accessibleName(input) === name);
  if (!found) throw new Error(`no field named ${name}`);
  return found;
}

// React tracks the value of a field itself, so the value goes through the native setter
// before the input event, as a browser does when a person types.
function type(input: HTMLInputElement | HTMLTextAreaElement, value: string): void {
  const prototype =
    input instanceof HTMLTextAreaElement
      ? HTMLTextAreaElement.prototype
      : HTMLInputElement.prototype;
  const setter = Object.getOwnPropertyDescriptor(prototype, "value")?.set;
  act(() => {
    setter?.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

// A person saves a form by pressing its submit button or Enter; both submit the form.
function submit(within: HTMLElement): void {
  const form = within.closest("form");
  if (!form) throw new Error("the field sits in no form");
  act(() => form.requestSubmit());
}

describe("the projects of an organisation", () => {
  afterEach(close);

  it("lets an Administrator of an organisation without projects create the first project on the full screen, and opens its Applications page", async () => {
    const acmeInstallation = installation({ role: "administrator" }, []);
    const history = open("/acme", acmeInstallation.transport);

    await eventually(() => expect(pageText()).toContain("Create the first project of Acme"));
    type(field("Name"), "Checkout API");
    type(field("Description"), "Payments of the web shop");
    submit(field("Name"));

    await eventually(() =>
      expect(history.location.pathname).toBe(
        "/acme/projects/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0p1/applications",
      ),
    );
    await eventually(() => expect(pageText()).toContain("No applications"));
    expect(acmeInstallation.projects).toEqual([
      expect.objectContaining({ name: "Checkout API", description: "Payments of the web shop" }),
    ]);
  });

  it("changes the address of a project link with an old name to the current name, and only after the project was read", async () => {
    const acmeInstallation = installation(
      { role: "project", onProjects: developer, projects: [checkoutId] },
      [checkoutApi()],
      { holdProjectReads: true },
    );
    const oldLink = "/acme/projects/payments-01kcp5w0g0e8r9v2m4t6x8z0p1/applications";
    const history = open(oldLink, acmeInstallation.transport);

    // Everything but the read of the project has answered by now.
    await wait(300);
    expect(history.location.pathname).toBe(oldLink);

    acmeInstallation.answerProjectReads();

    await eventually(() =>
      expect(history.location.pathname).toBe(
        "/acme/projects/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0p1/applications",
      ),
    );
  });

  it("shows a person who opens a project link of another organisation a page that does not exist and names no detail of it", async () => {
    const acmeInstallation = installation({ role: "administrator" }, [
      checkoutApi(),
      globexBilling(),
    ]);
    open(
      "/acme/projects/globex-billing-01kcp5w0g0e8r9v2m4t6x8z0q2/applications",
      acmeInstallation.transport,
    );

    await eventually(() => expect(mainHeading()).toBe("This page does not exist"));
    expect(pageText()).not.toMatch(/globex/i);
    expect(pageText()).not.toContain("Invoices of Globex");
  });

  it("shows a person who saves project settings after someone else changed them that the project changed, and keeps their input", async () => {
    const acmeInstallation = installation(
      { role: "project", onProjects: projectOwner, projects: [checkoutId] },
      [checkoutApi()],
      { someoneElseSaves: true },
    );
    open(
      "/acme/projects/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0p1/settings/general",
      acmeInstallation.transport,
    );

    await eventually(() => expect(field("Name").value).toBe("Checkout API"));
    type(field("Name"), "Payments API");
    type(field("Description"), "Card payments of the web shop");
    submit(field("Name"));

    await eventually(() => expect(pageText()).toContain("Changed by someone else"));
    expect(field("Name").value).toBe("Payments API");
    expect(field("Description").value).toBe("Card payments of the web shop");
    expect(acmeInstallation.projects[0].name).toBe("Checkout API");
  });
});
