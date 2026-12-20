import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { SetupPhase, SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it } from "vitest";
import { App } from "./App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// The core names the reason of a failure in an ErrorInfo (public API spec §10).
function apiError(code: Code, reason: string): ConnectError {
  return new ConnectError(reason, code, undefined, [
    { desc: ErrorInfoSchema, value: { reason, domain: "konfidence.cloud" } },
  ]);
}

function installationBeforeSetup(): Transport {
  return createRouterTransport(({ service }) => {
    service(SetupService, {
      getSetupState: () => ({ setupState: { phase: SetupPhase.REQUIRED } }),
    });
  });
}

function installationAfterSetup(browser: { hasSession: boolean }): Transport {
  return createRouterTransport(({ service }) => {
    service(SetupService, {
      getSetupState: () => {
        throw apiError(Code.NotFound, "SETUP_CLOSED");
      },
    });
    service(AuthService, {
      getSession: () => {
        if (!browser.hasSession) throw apiError(Code.Unauthenticated, "UNAUTHENTICATED");
        return {
          session: {
            accountId: "acc_ada",
            accountKind: AccountKind.SUPERADMIN,
            name: "Ada Lovelace",
            email: "ada@example.com",
            expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
          },
        };
      },
    });
    service(OrganisationService, {
      listOrganisations: () => {
        if (!browser.hasSession) throw apiError(Code.Unauthenticated, "UNAUTHENTICATED");
        return { organisations: [], totalSize: 0 };
      },
    });
    // A superadmin never holds a membership (member spec §4).
    service(MemberService, {
      listMyOrganisations: () => {
        if (!browser.hasSession) throw apiError(Code.Unauthenticated, "UNAUTHENTICATED");
        return { organisations: [] };
      },
    });
  });
}

type MyOrganisation = { id: string; name: string; slug: string };

const acme: MyOrganisation = { id: "org_01kcp5w0g0e8r9v2m4t6x8z0a1", name: "Acme", slug: "acme" };
const globex: MyOrganisation = {
  id: "org_01kcp5w0g0e8r9v2m4t6x8z0b2",
  name: "Globex",
  slug: "globex",
};

// Ada administers each of her organisations, so she holds every permission there
// (access spec §6).
const administratorPermissions = [
  "organisation.read",
  "organisation.edit",
  "webhook.edit",
  "role.edit",
  "role.bind",
  "serviceaccount.edit",
  "project.create",
  "project.read",
  "project.edit",
  "grant.request",
  "application.read",
  "application.edit",
  "rollout.edit",
  "values.edit",
  "release.create",
  "promotion.start",
  "promotion.pause",
  "promotion.cancel",
  "landscape.read",
  "landscapegroup.edit",
  "landscape.manage",
  "key.edit",
  "gate.override",
];

// An installation after the setup, with a logged-in member who administers the given
// organisations, none of which has a project yet.
// Only a superadmin reads the organisations of the installation, so the member gets
// permission_denied there, as the core answers (organisation spec §7).
function installationWithMember(organisations: MyOrganisation[]): Transport {
  function requireMemberOf(organisationId: string): void {
    if (!organisations.some((organisation) => organisation.id === organisationId)) {
      throw apiError(Code.NotFound, "NOT_FOUND");
    }
  }
  return createRouterTransport(({ service }) => {
    service(ProjectService, {
      listProjects: (request) => {
        requireMemberOf(request.organisationId);
        return { projects: [], totalSize: 0 };
      },
      getProject: () => {
        throw apiError(Code.NotFound, "NOT_FOUND");
      },
      // Without a readable project, the landing project is empty (project spec §9).
      getLandingProject: (request) => {
        requireMemberOf(request.organisationId);
        return {};
      },
    });
    service(RoleService, {
      getMyAccess: (request) => {
        requireMemberOf(request.organisationId);
        if (request.projectId !== "") throw apiError(Code.NotFound, "NOT_FOUND");
        return { permissions: administratorPermissions, canInvite: true };
      },
    });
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
      listMyOrganisations: () => ({
        organisations: [...organisations].sort((a, b) => a.name.localeCompare(b.name)),
      }),
    });
    service(OrganisationService, {
      listOrganisations: () => {
        throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
      },
      getOrganisationBySlug: () => {
        throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
      },
    });
  });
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

function mainHeading(): string | undefined {
  const heading = document.querySelector('h1, [role="heading"][aria-level="1"]');
  return heading?.textContent?.trim();
}

function pageText(): string {
  return document.body.textContent ?? "";
}

// An administrator without projects lands on the full screen that creates the first project
// (web spec §9d).
async function expectLandingOf(
  history: RouterHistory,
  organisation: MyOrganisation,
): Promise<void> {
  await eventually(() =>
    expect(pageText()).toContain(`Create the first project of ${organisation.name}`),
  );
  expect(history.location.pathname).toBe(`/${organisation.slug}`);
}

function breadcrumbs(): string[] | undefined {
  const trail = document.querySelector('[aria-label="Breadcrumbs"]');
  if (!trail) return undefined;
  return Array.from(trail.querySelectorAll("li"), (crumb) => (crumb.textContent ?? "").trim());
}

// An action is a button or a link, because a person presses both alike.
function action(name: string): HTMLElement {
  const found = Array.from(
    document.querySelectorAll<HTMLElement>('button, a, [role="button"], [role="link"]'),
  ).find((candidate) => (candidate.textContent ?? "").trim() === name);
  if (!found) throw new Error(`no button or link named ${name}`);
  return found;
}

// The button of the user menu shows initials, so only its label names it.
function userMenu(): HTMLElement {
  const found = document.querySelector<HTMLElement>('button[aria-label="User menu"]');
  if (!found) throw new Error("no user menu");
  return found;
}

function menuItem(name: string): HTMLElement {
  const found = Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]')).find(
    (candidate) => (candidate.textContent ?? "").trim() === name,
  );
  if (!found) throw new Error(`no menu item named ${name}`);
  return found;
}

describe("the start page", () => {
  afterEach(() => {
    act(() => root?.unmount());
    root = undefined;
    document.body.innerHTML = "";
  });

  it("leads a person who opens / before the setup to /setup", async () => {
    const history = open("/", installationBeforeSetup());

    await eventually(() => expect(history.location.pathname).toBe("/setup"));
  });

  it("leads a person without a session who opens / after the setup to the login", async () => {
    const history = open("/", installationAfterSetup({ hasSession: false }));

    await eventually(() => expect(mainHeading()).toBe("Log in"));
    expect(history.location.pathname).toBe("/login");
  });

  it("leads a superadmin with a live session who opens / after the setup to the list of organisations", async () => {
    const history = open("/", installationAfterSetup({ hasSession: true }));

    await eventually(() => expect(mainHeading()).toBe("Organisations"));
    expect(history.location.pathname).toBe("/admin/organisations");
  });
});

describe("a member in their organisations", () => {
  afterEach(() => {
    act(() => root?.unmount());
    root = undefined;
    document.body.innerHTML = "";
  });

  it("lets a member of two organisations who opens / pick one, and switch to the other in the user menu", async () => {
    const history = open("/", installationWithMember([globex, acme]));

    await eventually(() => expect(mainHeading()).toBe("Choose an organisation"));
    action("Acme");
    action("Globex");
    act(() => action("Acme").click());

    await expectLandingOf(history, acme);

    act(() => userMenu().click());
    await eventually(() => menuItem("Globex"));
    act(() => menuItem("Globex").click());

    await expectLandingOf(history, globex);
  });

  it("leads an administrator from the landing through the user menu to the members of the organisation", async () => {
    const history = open("/acme", installationWithMember([acme]));

    await expectLandingOf(history, acme);
    act(() => userMenu().click());
    await eventually(() => menuItem("Organisation settings"));
    act(() => menuItem("Organisation settings").click());

    await eventually(() => expect(history.location.pathname).toBe("/acme/settings/members"));
    expect(pageText()).not.toContain("This page does not exist");
  });

  it.each([
    ["the address of an organisation they do not belong to", "/initech"],
    ["the organisations of the installation", "/admin/organisations"],
  ])(
    "shows a member who opens %s a page that does not exist and names no detail",
    async (_, path) => {
      open(path, installationWithMember([acme]));

      await eventually(() => expect(pageText()).toContain("This page does not exist"));
      expect(pageText()).toContain("Or you have no access to it.");
      action("Go to your organisation");
      expect(breadcrumbs()).toBeUndefined();
      expect(pageText()).not.toMatch(/initech/i);
      expect(mainHeading()).not.toBe("Organisations");
    },
  );

  it("shows a member who opens an unknown page of their organisation whom to ask, and the way back to its landing", async () => {
    const history = open("/acme/reports", installationWithMember([acme]));

    await eventually(() => expect(pageText()).toContain("This page does not exist"));
    expect(pageText()).toContain("Or you have no access to it.");
    expect(pageText()).toContain("Ask an administrator of Acme.");
    act(() => action("Go to projects").click());

    await expectLandingOf(history, acme);
  });
});
