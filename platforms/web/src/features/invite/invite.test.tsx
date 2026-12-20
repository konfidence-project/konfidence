import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
  Code,
  ConnectError,
  createRouterTransport,
  type ConnectRouter,
  type Transport,
} from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import {
  LinkKind as MemberLinkKind,
  MemberService,
} from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { ApplicationService } from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "../../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// A token has 43 characters of base64url (setup spec §5).
const token = "SW52aXRlLWZvci1hZGEtdG8tam9pbi1hY21lLXJvYm9";

// The issuer shows the key in base32, 32 characters (issuer spec §5.3).
const authenticatorKey = "JBSWY3DPEHPK3PXPKZXW6ZLSMFRWK3TU";
// The code that the authenticator app of the person shows now.
const appCode = "492039";
const recoveryCodes = [
  "7kq2-m9xa",
  "c4hn-p8tw",
  "zr6e-3bdk",
  "u2fy-q7mj",
  "x9sa-v5gn",
  "4wtc-ke8r",
  "h3zp-d6uq",
  "n8mb-2yfx",
  "s5jv-a9ce",
  "g7rk-w4ht",
];

type Organisation = { id: string; name: string; slug: string };
const acme: Organisation = { id: "org_acme", name: "Acme", slug: "acme" };
const globex: Organisation = { id: "org_globex", name: "Globex", slug: "globex" };

type Account = {
  id: string;
  kind: AccountKind;
  name: string;
  email: string;
  organisations: Organisation[];
};

const superadmin: Account = {
  id: "acc_grace",
  kind: AccountKind.SUPERADMIN,
  name: "Grace Hopper",
  email: "grace@example.com",
  organisations: [],
};

// Ada already belongs to Globex and logs in with her passkey.
function adaOfGlobex(): Account {
  return {
    id: "acc_ada",
    kind: AccountKind.MEMBER,
    name: "Ada Lovelace",
    email: "ada@acme.example",
    organisations: [globex],
  };
}

// A project of an organisation. Its ID is the base32 form of a UUIDv7 (public API spec §6).
type Project = { id: string; organisationId: string; name: string; description: string };

const payments: Project = {
  id: "prj_01kcp5w0g0e8r9v2m4t6x8z0p3",
  organisationId: acme.id,
  name: "Payments",
  description: "Card payments and refunds",
};

// The resource segment of a project in a path: name as slug, then the ID without its prefix
// (web spec §6).
function segmentOf(project: Project): string {
  return `${project.name.toLowerCase()}-${project.id.slice("prj_".length)}`;
}

// The invite makes Ada an administrator of Acme, so she holds every permission of the
// organisation (access spec §6). This test keeps her an administrator of Globex too.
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

// The installation as the browser sees it: the invite of Ada to Acme, the accounts, the
// session cookie, the projects, and every password that reached the API.
type Installation = {
  liveToken: string | undefined;
  accounts: Account[];
  session: Account | undefined;
  passwordsSent: string[];
  projects: Project[];
};

// The projects as the core serves them to a member of their organisation. Nobody visited a
// project yet, so the landing is the first project by name, or none (project spec §9).
function serveProjects(router: ConnectRouter, installation: Installation): void {
  function requireMemberOf(organisationId: string): void {
    const caller = installation.session;
    if (caller === undefined) throw apiError(Code.Unauthenticated, "UNAUTHENTICATED");
    if (!caller.organisations.some((organisation) => organisation.id === organisationId)) {
      throw apiError(Code.NotFound, "NOT_FOUND");
    }
  }
  function projectsOf(organisationId: string): Project[] {
    requireMemberOf(organisationId);
    return installation.projects
      .filter((project) => project.organisationId === organisationId)
      .sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
  }
  function find(organisationId: string, projectId: string): Project {
    const found = projectsOf(organisationId).find((project) => project.id === projectId);
    if (!found) throw apiError(Code.NotFound, "NOT_FOUND");
    return found;
  }
  const asMessage = (project: Project) => ({
    ...project,
    etag: "1",
    createTime: timestampFromDate(new Date("2026-11-02T09:00:00Z")),
  });

  router.service(ApplicationService, {
    listApplications: () => ({}),
  });
  router.service(ProjectService, {
    listProjects: (request) => {
      const text = /^text : "(.*)"$/.exec(request.filter.trim())?.[1]?.toLowerCase() ?? "";
      const matching = projectsOf(request.organisationId).filter((project) =>
        project.name.toLowerCase().includes(text),
      );
      return {
        projects: matching.slice(0, request.pageSize || 50).map(asMessage),
        totalSize: matching.length,
      };
    },
    getProject: (request) => ({
      project: asMessage(find(request.organisationId, request.projectId)),
    }),
    getLandingProject: (request) => {
      const landing = projectsOf(request.organisationId)[0];
      return landing ? { project: asMessage(landing) } : {};
    },
    markProjectVisited: (request) => {
      find(request.organisationId, request.projectId);
      return {};
    },
  });
  router.service(RoleService, {
    getMyAccess: (request) => {
      requireMemberOf(request.organisationId);
      if (request.projectId !== "") find(request.organisationId, request.projectId);
      return { permissions: administratorPermissions, canInvite: true };
    },
  });
}

// The core names the reason of a failure in an ErrorInfo (public API spec §10).
function apiError(code: Code, reason: string): ConnectError {
  return new ConnectError(reason, code, undefined, [
    { desc: ErrorInfoSchema, value: { reason, domain: "konfidence.cloud" } },
  ]);
}

function inviteInstallation(
  options: {
    liveToken?: string;
    accounts?: Account[];
    session?: Account;
    projects?: Project[];
  } = {},
): { installation: Installation; transport: Transport } {
  const installation: Installation = {
    liveToken: options.liveToken,
    accounts: options.accounts ?? [],
    session: options.session,
    passwordsSent: [],
    projects: options.projects ?? [],
  };
  const invitedEmail = "ada@acme.example";
  let pendingName = "";

  function requireLiveInvite(sent: string): void {
    if (installation.liveToken === undefined || sent !== installation.liveToken) {
      throw apiError(Code.FailedPrecondition, "MEMBER_LINK_INVALID");
    }
  }
  function memberOfInvite(): Account | undefined {
    return installation.accounts.find(
      (account) => account.kind === AccountKind.MEMBER && account.email === invitedEmail,
    );
  }
  function requireNewAccount(): void {
    if (memberOfInvite() !== undefined) {
      throw apiError(Code.FailedPrecondition, "MEMBER_ACCOUNT_EXISTS");
    }
  }
  function requireName(name: string): void {
    if (name.trim() === "") throw apiError(Code.InvalidArgument, "INVALID_REQUEST");
  }
  // An invite ends in a new account with the membership, and a session that replaces the
  // session of the browser (member spec §6).
  function joinAsNewAccount(): void {
    const account: Account = {
      id: "acc_ada",
      kind: AccountKind.MEMBER,
      name: pendingName,
      email: invitedEmail,
      organisations: [acme],
    };
    installation.accounts.push(account);
    installation.session = account;
    installation.liveToken = undefined;
  }
  function requireSession(): Account {
    if (installation.session === undefined) {
      throw apiError(Code.Unauthenticated, "UNAUTHENTICATED");
    }
    return installation.session;
  }

  const transport = createRouterTransport((router) => {
    const { service } = router;
    serveProjects(router, installation);
    service(SetupService, {
      getSetupState: () => {
        throw apiError(Code.NotFound, "SETUP_CLOSED");
      },
    });
    service(MemberService, {
      checkLink: (request) => {
        requireLiveInvite(request.token);
        return {
          kind: MemberLinkKind.INVITE,
          email: invitedEmail,
          organisationName: acme.name,
          accountExists: memberOfInvite() !== undefined,
        };
      },
      beginPasskey: (request) => {
        requireLiveInvite(request.token);
        requireNewAccount();
        requireName(request.name);
        pendingName = request.name;
        return { creationOptionsJson: "{}" };
      },
      finishPasskey: (request) => {
        requireLiveInvite(request.token);
        if (request.responseJson === "") {
          throw apiError(Code.FailedPrecondition, "MEMBER_PASSKEY_INVALID");
        }
        joinAsNewAccount();
        return {};
      },
      beginPassword: (request) => {
        installation.passwordsSent.push(request.password);
        requireLiveInvite(request.token);
        requireNewAccount();
        requireName(request.name);
        pendingName = request.name;
        return {
          key: authenticatorKey,
          otpauthUri: `otpauth://totp/Konfidence:ada%40acme.example?secret=${authenticatorKey}&issuer=Konfidence`,
        };
      },
      finishPassword: (request) => {
        requireLiveInvite(request.token);
        if (request.code !== appCode) {
          throw apiError(Code.FailedPrecondition, "AUTHENTICATOR_CODE_INVALID");
        }
        joinAsNewAccount();
        return { recoveryCodes };
      },
      joinOrganisation: (request) => {
        const caller = requireSession();
        requireLiveInvite(request.token);
        if (caller.kind !== AccountKind.MEMBER || caller.email !== invitedEmail) {
          throw apiError(Code.FailedPrecondition, "MEMBER_ACCOUNT_MISMATCH");
        }
        caller.organisations.push(acme);
        installation.liveToken = undefined;
        return { organisation: acme };
      },
      listMyOrganisations: () => {
        const caller = requireSession();
        const organisations = [...caller.organisations].sort((a, b) =>
          a.name.localeCompare(b.name),
        );
        return { organisations };
      },
    });
    service(AuthService, {
      getSession: () => {
        const caller = requireSession();
        return {
          session: {
            accountId: caller.id,
            accountKind: caller.kind,
            name: caller.name,
            email: caller.email,
            expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
          },
        };
      },
      logout: () => {
        installation.session = undefined;
        return {};
      },
      beginPasskey: () => ({
        challengeId: "5f0c2b1e-8d3a-4c57-9e21-7a6b4d0f3c98",
        requestOptionsJson: "{}",
      }),
      // The passkey of the browser belongs to the member with the invited address.
      finishPasskey: () => {
        const owner = memberOfInvite();
        if (owner === undefined) throw apiError(Code.Unauthenticated, "LOGIN_FAILED");
        installation.session = owner;
        return {};
      },
    });
    service(OrganisationService, {
      listOrganisations: () => {
        const caller = requireSession();
        if (caller.kind !== AccountKind.SUPERADMIN) {
          throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
        }
        return { organisations: [], totalSize: 0 };
      },
    });
  });
  return { installation, transport };
}

let root: Root | undefined;

// open returns the history, whose location is what the address bar of a browser shows.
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

function findTextbox(name: string): HTMLInputElement | undefined {
  return Array.from(document.querySelectorAll<HTMLInputElement>("input")).find(
    (input) => accessibleName(input) === name,
  );
}

function textbox(name: string): HTMLInputElement {
  const found = findTextbox(name);
  if (!found) throw new Error(`no textbox named ${name}`);
  return found;
}

function button(name: string): HTMLButtonElement {
  const found = Array.from(
    document.querySelectorAll<HTMLButtonElement>('button, [role="button"]'),
  ).find((candidate) => accessibleName(candidate) === name);
  if (!found) throw new Error(`no button named ${name}`);
  return found;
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

function errorAt(field: string): string {
  return textOfIds(textbox(field).getAttribute("aria-describedby"));
}

// The key shows in groups of 4 characters, so the page text counts without its spaces.
function pageShowsKey(key: string): boolean {
  return pageText().replace(/\s+/g, "").includes(key);
}

// Without a project, the landing of an administrator is the full screen that creates the first
// project of the organisation (web spec §9d).
async function expectLandingOf(history: RouterHistory, organisation: Organisation): Promise<void> {
  await eventually(() =>
    expect(pageText()).toContain(`Create the first project of ${organisation.name}`),
  );
  expect(history.location.pathname).toBe(`/${organisation.slug}`);
}

async function expectApplicationsOf(history: RouterHistory, project: Project): Promise<void> {
  const organisation = [acme, globex].find((candidate) => candidate.id === project.organisationId);
  await eventually(() =>
    expect(history.location.pathname).toBe(
      `/${organisation?.slug}/projects/${segmentOf(project)}/applications`,
    ),
  );
  await eventually(() => expect(pageText()).toContain("No applications"));
}

async function chooseName(name: string): Promise<void> {
  await eventually(() => expect(mainHeading()).toBe("Join Acme"));
  await eventually(() => textbox("Name"));
  type(textbox("Name"), name);
}

async function choosePassword(password: string): Promise<void> {
  act(() => button("Use a password instead").click());
  await eventually(() => expect(mainHeading()).toBe("Choose a password"));
  type(textbox("Password"), password);
  act(() => button("Continue").click());
}

async function enterAppCode(code: string): Promise<void> {
  await eventually(() => expect(mainHeading()).toBe("Add an authenticator app"));
  type(textbox("Code"), code);
  act(() => button("Continue").click());
}

const stayingPending = (signal: AbortSignal | undefined): Promise<never> =>
  new Promise((_, reject) => {
    signal?.addEventListener("abort", () =>
      reject(new DOMException("The operation was aborted.", "AbortError")),
    );
  });

describe("the invite page", () => {
  beforeEach(() => {
    // jsdom has no WebAuthn. These stubs stand in for the browser and its passkey dialog.
    vi.stubGlobal("PublicKeyCredential", {
      parseCreationOptionsFromJSON: (options: unknown) => options,
      parseRequestOptionsFromJSON: (options: unknown) => options,
    });
    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: {
        create: async () => ({ toJSON: () => ({ id: "credential", type: "public-key" }) }),
        // The autofill of the login page waits until the person picks a passkey or the page
        // ends it. The button gets the passkey at once.
        get: (options?: CredentialRequestOptions) =>
          options?.mediation === "conditional"
            ? stayingPending(options.signal)
            : Promise.resolve({
                rawId: new Uint8Array([7, 42, 250, 0, 19, 133]).buffer,
                toJSON: () => ({ id: "credential", type: "public-key" }),
              }),
      },
    });
  });

  afterEach(() => {
    act(() => root?.unmount());
    root = undefined;
    document.body.innerHTML = "";
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, "credentials");
  });

  it("opens the landing of the organisation after an invited person chooses a password, adds the authenticator, and saves the codes", async () => {
    const { transport } = inviteInstallation({ liveToken: token });
    const history = open(`/invite#${token}`, transport);

    await chooseName("Ada Lovelace");
    expect(pageText()).toContain("You become its administrator and log in with ada@acme.example.");
    await choosePassword("correct horse battery staple");
    await eventually(() => expect(mainHeading()).toBe("Add an authenticator app"));
    expect(pageText()).toContain("Cannot scan it? Enter this key:");
    expect(pageShowsKey(authenticatorKey)).toBe(true);
    await enterAppCode(appCode);

    await eventually(() => expect(mainHeading()).toBe("Save your recovery codes"));
    for (const code of recoveryCodes) expect(pageText()).toContain(code);
    act(() => button("I saved the codes").click());

    await expectLandingOf(history, acme);
  });

  it("opens the landing of the organisation after an invited person creates a passkey", async () => {
    const { transport } = inviteInstallation({ liveToken: token, projects: [payments] });
    const history = open(`/invite#${token}`, transport);

    await chooseName("Ada Lovelace");
    act(() => button("Create passkey").click());

    await expectApplicationsOf(history, payments);
  });

  it("shows the error at the field and keeps the same key when a person mistypes the code of the new authenticator", async () => {
    const { transport } = inviteInstallation({ liveToken: token });
    const history = open(`/invite#${token}`, transport);
    await chooseName("Ada Lovelace");
    await choosePassword("correct horse battery staple");

    await enterAppCode("492093");

    await eventually(() =>
      expect(errorAt("Code")).toContain(
        "This code is not valid. Enter the code that the app shows now.",
      ),
    );
    expect(textbox("Code").getAttribute("aria-invalid")).toBe("true");
    expect(mainHeading()).toBe("Add an authenticator app");
    expect(pageShowsKey(authenticatorKey)).toBe(true);

    // The key on the page stays valid, so the code that the app shows now finishes the invite.
    await enterAppCode(appCode);
    await eventually(() => expect(mainHeading()).toBe("Save your recovery codes"));
    act(() => button("I saved the codes").click());
    await expectLandingOf(history, acme);
  });

  it("shows no token in the address bar of a person who opens an invite, and still finishes the invite with it", async () => {
    const { transport } = inviteInstallation({ liveToken: token });
    const history = open(`/invite#${token}`, transport);

    await chooseName("Ada Lovelace");
    expect(history.location.href).toBe("/invite");
    expect(history.location.hash).toBe("");

    act(() => button("Create passkey").click());
    await expectLandingOf(history, acme);
  });

  it("lets a person with an account log in, confirm, and land in the new organisation", async () => {
    const { transport } = inviteInstallation({ liveToken: token, accounts: [adaOfGlobex()] });
    const history = open(`/invite#${token}`, transport);

    await eventually(() =>
      expect(pageText()).toContain("ada@acme.example already has an account."),
    );
    act(() => button("Log in to join").click());

    await eventually(() => expect(mainHeading()).toBe("Log in"));
    expect(history.location.pathname).toBe("/login");
    expect(new URLSearchParams(history.location.search).get("return")).toBe("/invite");
    await eventually(() => button("Use a passkey"));
    act(() => button("Use a passkey").click());

    await eventually(() => expect(mainHeading()).toBe("Join Acme"));
    await eventually(() => button("Join"));
    act(() => button("Join").click());

    await expectLandingOf(history, acme);
  });

  it("sends a person whose session ended while the invite was open to the login, which returns to the invite", async () => {
    const ada = adaOfGlobex();
    const { installation, transport } = inviteInstallation({
      liveToken: token,
      accounts: [ada],
      session: ada,
    });
    const history = open(`/invite#${token}`, transport);
    await eventually(() => expect(pageText()).toContain("You join as ada@acme.example."));

    installation.session = undefined;
    act(() => button("Join").click());

    await eventually(() => expect(mainHeading()).toBe("Log in"));
    expect(pageText()).not.toContain("Something went wrong. Try again.");
    expect(history.location.pathname).toBe("/login");
    expect(new URLSearchParams(history.location.search).get("return")).toBe("/invite");
    await eventually(() => button("Use a passkey"));
    act(() => button("Use a passkey").click());

    await eventually(() => expect(mainHeading()).toBe("Join Acme"));
    await eventually(() => button("Join"));
    act(() => button("Join").click());

    await expectLandingOf(history, acme);
  });

  it("warns a logged-in superadmin who opens an invite that joining ends that session", async () => {
    const { transport } = inviteInstallation({ liveToken: token, session: superadmin });
    open(`/invite#${token}`, transport);

    await eventually(() => expect(mainHeading()).toBe("Join Acme"));
    await eventually(() =>
      expect(pageText()).toContain(
        "You are logged in as a superadmin. Joining ends that session in this browser.",
      ),
    );
  });

  it.each([
    ["a used or expired invite", `/invite#${token}`],
    ["the invite page without a link", "/invite"],
  ])("tells a person who opens %s that the link does not work and whom to ask", async (_, url) => {
    const { transport } = inviteInstallation();
    open(url, transport);

    await eventually(() => expect(mainHeading()).toBe("This invite link does not work"));
    expect(pageText()).toContain(
      "The link is wrong, used, or expired. Ask the person who invited you for a new one.",
    );
    expect(findTextbox("Name")).toBeUndefined();
  });

  it.each([
    ["14 characters", "fourteen-chars"],
    // 14 letters with a combining accent count as 14 characters after NFC, not 28.
    ["14 accented letters typed as letter and accent", "e\u0301".repeat(14)],
  ])(
    "names the minimum at the field and sends nothing for a password of %s",
    async (_, password) => {
      const { installation, transport } = inviteInstallation({ liveToken: token });
      open(`/invite#${token}`, transport);
      await chooseName("Ada Lovelace");

      await choosePassword(password);

      await eventually(() => expect(errorAt("Password")).toContain("Use at least 15 characters."));
      expect(textbox("Password").getAttribute("aria-invalid")).toBe("true");
      expect(mainHeading()).toBe("Choose a password");
      expect(installation.passwordsSent).toEqual([]);
    },
  );
});
