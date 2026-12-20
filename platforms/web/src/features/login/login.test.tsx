import { durationFromMs, timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
  Code,
  ConnectError,
  createRouterTransport,
  type ConnectRouter,
  type Transport,
} from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema, RetryInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { ApplicationService } from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { SetupPhase, SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { SuperadminService } from "kden-api/konfidence/superadmin/v1alpha1/superadmin_service_pb";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "../../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const challengeId = "5f0c2b1e-8d3a-4c57-9e21-7a6b4d0f3c98";
const credentialId = new Uint8Array([7, 42, 250, 0, 19, 133]);

// The core names the reason of a failure in an ErrorInfo (public API spec §10).
function apiError(code: Code, reason: string): ConnectError {
  return new ConnectError(reason, code, undefined, [
    { desc: ErrorInfoSchema, value: { reason, domain: "konfidence.cloud" } },
  ]);
}

// The session cookie stays invisible to the page, so the browser only has one or has none.
type Browser = { hasSession: boolean };

function requireSession(browser: Browser): void {
  if (!browser.hasSession) throw apiError(Code.Unauthenticated, "UNAUTHENTICATED");
}

function sessionOf(browser: Browser) {
  requireSession(browser);
  return {
    session: {
      accountId: "acc_ada",
      accountKind: AccountKind.SUPERADMIN,
      name: "Ada Lovelace",
      email: "ada@example.com",
      expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
    },
  };
}

// An installation after the setup. It knows one passkey, unless the test refuses that one too.
function installation(browser: Browser, options: { knowsPasskey: boolean }): Transport {
  return createRouterTransport(({ service }) => {
    service(SetupService, {
      getSetupState: () => {
        throw apiError(Code.NotFound, "SETUP_CLOSED");
      },
    });
    service(AuthService, {
      getSession: () => sessionOf(browser),
      beginPasskey: () => ({ challengeId, requestOptionsJson: "{}" }),
      finishPasskey: (request) => {
        const isKnown =
          options.knowsPasskey &&
          request.challengeId === challengeId &&
          request.credentialId.join() === credentialId.join() &&
          request.responseJson !== "";
        if (!isKnown) throw apiError(Code.Unauthenticated, "LOGIN_FAILED");
        browser.hasSession = true;
        return {};
      },
    });
    service(OrganisationService, {
      listOrganisations: () => {
        requireSession(browser);
        return { organisations: [], totalSize: 0 };
      },
      createOrganisation: (request) => {
        requireSession(browser);
        return { organisation: { id: "org_acme", name: request.name, slug: request.slug } };
      },
    });
    service(SuperadminService, {
      listSuperadmins: () => {
        requireSession(browser);
        return {
          superadmins: [{ id: "acc_ada", name: "Ada Lovelace", email: "ada@example.com" }],
          totalSize: 1,
        };
      },
    });
  });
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

function accessibleName(element: HTMLElement): string {
  const labelledBy = element.getAttribute("aria-labelledby");
  if (labelledBy) {
    return labelledBy
      .split(/\s+/)
      .map((id) => document.getElementById(id)?.textContent ?? "")
      .join(" ")
      .trim();
  }
  const label = element.getAttribute("aria-label");
  if (label) return label.trim();
  const labels = (element as HTMLInputElement).labels;
  if (labels && labels.length > 0) return (labels[0].textContent ?? "").trim();
  return (element.textContent ?? "").trim();
}

function textbox(name: string): HTMLInputElement {
  const found = Array.from(document.querySelectorAll<HTMLInputElement>("input")).find(
    (input) => accessibleName(input) === name,
  );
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

function alerts(): string[] {
  return Array.from(document.querySelectorAll('[role="alert"]')).map((alert) =>
    (alert.textContent ?? "").trim(),
  );
}

async function logInWithPasskey(): Promise<void> {
  await eventually(() => expect(mainHeading()).toBe("Log in"));
  await eventually(() => button("Use a passkey"));
  act(() => button("Use a passkey").click());
}

// The passkey dialog of the browser, which a person confirms or closes.
function passkeyDialog(answer: () => Promise<unknown>): void {
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: { create: async () => null, get: answer },
  });
}

describe("the login page", () => {
  beforeEach(() => {
    // jsdom has no WebAuthn. These stubs stand in for the browser and its passkey dialog.
    vi.stubGlobal("PublicKeyCredential", {
      parseCreationOptionsFromJSON: (options: unknown) => options,
      parseRequestOptionsFromJSON: (options: unknown) => options,
    });
    passkeyDialog(async () => ({
      rawId: credentialId.slice().buffer,
      toJSON: () => ({ id: "credential", type: "public-key" }),
    }));
  });

  afterEach(() => {
    act(() => root?.unmount());
    root = undefined;
    document.body.innerHTML = "";
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, "credentials");
  });

  it("stays open and names no cause when the installation refuses the passkey", async () => {
    const history = open("/login", installation({ hasSession: false }, { knowsPasskey: false }));

    await logInWithPasskey();

    await eventually(() => expect(alerts()).toEqual(["Login failed. Try again."]));
    expect(mainHeading()).toBe("Log in");
    expect(history.location.pathname).toBe("/login");
  });

  it("stays open and shows the same message when a person closes the passkey dialog", async () => {
    passkeyDialog(async () => {
      throw new DOMException("The operation was not allowed.", "NotAllowedError");
    });
    const history = open("/login", installation({ hasSession: false }, { knowsPasskey: true }));

    await logInWithPasskey();

    await eventually(() => expect(alerts()).toEqual(["Login failed. Try again."]));
    expect(mainHeading()).toBe("Log in");
    expect(history.location.pathname).toBe("/login");
  });

  it("opens the return path after the login", async () => {
    const history = open(
      `/login?return=${encodeURIComponent("/admin/settings/superadmins")}`,
      installation({ hasSession: false }, { knowsPasskey: true }),
    );

    await logInWithPasskey();

    await eventually(() => expect(mainHeading()).toBe("Superadmins"));
    expect(history.location.pathname).toBe("/admin/settings/superadmins");
  });

  it.each(["https://evil.example/admin", "//evil.example/admin", "/\\evil.example/admin"])(
    "ignores the return path %s on another origin and opens the list of organisations",
    async (foreign) => {
      const history = open(
        `/login?return=${encodeURIComponent(foreign)}`,
        installation({ hasSession: false }, { knowsPasskey: true }),
      );

      await logInWithPasskey();

      await eventually(() => expect(mainHeading()).toBe("Organisations"));
      expect(history.location.href).toBe("/admin/organisations");
    },
  );
});

describe("an expired session", () => {
  beforeEach(() => {
    // jsdom has no WebAuthn. These stubs stand in for the browser and its passkey dialog.
    vi.stubGlobal("PublicKeyCredential", {
      parseCreationOptionsFromJSON: (options: unknown) => options,
      parseRequestOptionsFromJSON: (options: unknown) => options,
    });
    passkeyDialog(async () => ({
      rawId: credentialId.slice().buffer,
      toJSON: () => ({ id: "credential", type: "public-key" }),
    }));
  });

  afterEach(() => {
    act(() => root?.unmount());
    root = undefined;
    document.body.innerHTML = "";
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, "credentials");
  });

  it("opens the login for a person who opens a page, and returns to that page afterwards", async () => {
    const history = open(
      "/admin/settings/superadmins",
      installation({ hasSession: false }, { knowsPasskey: true }),
    );

    await eventually(() => expect(history.location.pathname).toBe("/login"));
    await logInWithPasskey();

    await eventually(() => expect(mainHeading()).toBe("Superadmins"));
    expect(history.location.pathname).toBe("/admin/settings/superadmins");
  });

  it("opens the login for a superadmin who presses a button, and returns to the same page afterwards", async () => {
    const browser: Browser = { hasSession: true };
    const history = open("/admin/organisations/new", installation(browser, { knowsPasskey: true }));
    await eventually(() => expect(mainHeading()).toBe("New organisation"));
    await eventually(() => textbox("Name"));
    type(textbox("Name"), "Acme Robotics");
    type(textbox("Address"), "acme-robotics");
    type(textbox("E-mail address"), "grace@example.com");

    browser.hasSession = false;
    act(() => button("Create organisation").click());

    await eventually(() => expect(history.location.pathname).toBe("/login"));
    await logInWithPasskey();

    await eventually(() => expect(mainHeading()).toBe("New organisation"));
    expect(history.location.pathname).toBe("/admin/organisations/new");
  });
});

// Grace joined Acme Robotics with a password and an authenticator app. She also holds a passkey.
const grace = {
  name: "Grace Hopper",
  email: "grace@example.com",
  password: "kettle harbour violet 42",
  code: "492039",
  recoveryCode: "h7k3-m9qp",
  passkeyId: new Uint8Array([91, 3, 177, 64, 12, 230]),
};
const acme = { id: "org_acme", name: "Acme Robotics", slug: "acme-robotics" };

// A project of Acme Robotics. Its ID is the base32 form of a UUIDv7 (public API spec §6).
type Project = { id: string; name: string; description: string };

const billing: Project = {
  id: "prj_01kcp5w0g0e8r9v2m4t6x8z0b7",
  name: "Billing",
  description: "",
};
const payments: Project = {
  id: "prj_01kcp5w0g0e8r9v2m4t6x8z0p3",
  name: "Payments",
  description: "Card payments and refunds",
};

// The resource segment of a project in a path: name as slug, then the ID without its prefix
// (web spec §6).
function segmentOf(project: Project): string {
  return `${project.name.toLowerCase()}-${project.id.slice("prj_".length)}`;
}

// Grace administers Acme Robotics, so she holds every permission of the organisation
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

// The authenticator app that Grace adds after she used a recovery code.
const newAuthenticator = {
  key: "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP",
  code: "281904",
  recoveryCodes: [
    "2bcd-efgh",
    "3jkm-npqr",
    "4stu-vwxy",
    "5z23-4567",
    "689a-bcde",
    "7fgh-jkmn",
    "8pqr-stuv",
    "9wxy-z234",
    "a567-89ab",
    "bcde-fghj",
  ],
};

const fiveMinutes = 5 * 60 * 1000;

// What the core knows about the address beside the account: how long it waits after failed
// attempts, counted from the next password, and whether a password login ran out before its
// second factor.
type Core = {
  waitMs: number;
  loginTookTooLong: boolean;
  secondFactorWaitMs?: number;
  // How many of the first BeginPasskey calls fail, as a network failure does.
  beginPasskeyFailures?: number;
  // The projects of Acme Robotics, and the project that Grace opened last there.
  projects?: Project[];
  lastProjectId?: string;
};

// The projects of Acme Robotics as the core serves them to Grace. The landing is the last
// project while she reads it, else the first by name, else none (project spec §9).
function serveProjects(router: ConnectRouter, browser: Browser, core: Core): void {
  const projects = () =>
    [...(core.projects ?? [])].sort(
      (a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id),
    );
  const asMessage = (project: Project) => ({
    ...project,
    organisationId: acme.id,
    etag: "1",
    createTime: timestampFromDate(new Date("2026-11-02T09:00:00Z")),
  });
  const requireAcme = (organisationId: string) => {
    if (organisationId !== acme.id) throw apiError(Code.NotFound, "NOT_FOUND");
  };
  const find = (organisationId: string, projectId: string): Project => {
    requireAcme(organisationId);
    const found = projects().find((project) => project.id === projectId);
    if (!found) throw apiError(Code.NotFound, "NOT_FOUND");
    return found;
  };

  router.service(ApplicationService, {
    listApplications: () => ({}),
  });
  router.service(ProjectService, {
    listProjects: (request) => {
      requireSession(browser);
      requireAcme(request.organisationId);
      const text = /^text : "(.*)"$/.exec(request.filter.trim())?.[1]?.toLowerCase() ?? "";
      const matching = projects().filter((project) => project.name.toLowerCase().includes(text));
      return {
        projects: matching.slice(0, request.pageSize || 50).map(asMessage),
        totalSize: matching.length,
      };
    },
    getProject: (request) => {
      requireSession(browser);
      return { project: asMessage(find(request.organisationId, request.projectId)) };
    },
    getLandingProject: (request) => {
      requireSession(browser);
      requireAcme(request.organisationId);
      const last = projects().find((project) => project.id === core.lastProjectId);
      const landing = last ?? projects()[0];
      return landing ? { project: asMessage(landing) } : {};
    },
    markProjectVisited: (request) => {
      requireSession(browser);
      core.lastProjectId = find(request.organisationId, request.projectId).id;
      return {};
    },
  });
  router.service(RoleService, {
    getMyAccess: (request) => {
      requireSession(browser);
      requireAcme(request.organisationId);
      if (request.projectId !== "") find(request.organisationId, request.projectId);
      return { permissions: administratorPermissions, canInvite: true };
    },
  });
}

function loginDelayed(waitMs: number): ConnectError {
  return new ConnectError("LOGIN_DELAYED", Code.ResourceExhausted, undefined, [
    { desc: ErrorInfoSchema, value: { reason: "LOGIN_DELAYED", domain: "konfidence.cloud" } },
    { desc: RetryInfoSchema, value: { retryDelay: durationFromMs(waitMs) } },
  ]);
}

// An installation with one organisation and its administrator Grace. It answers as the issuer
// does: one message for every failed login, and a passkey ceremony that lives 5 minutes.
function memberInstallation(browser: Browser, core: Core): Transport {
  type PasswordLogin = { step: "second factor" | "new authenticator" };
  const passwordLogins = new Map<string, PasswordLogin>();
  const ceremonies = new Map<string, { challenge: string; issuedAt: number }>();
  let issued = 0;
  let beginPasskeyFailed = 0;
  let waitsUntil: number | undefined;
  let secondFactorWaitsUntil: number | undefined;

  // The wait after a failed second factor starts with the first attempt and holds for both kinds.
  function requireNoSecondFactorWait(): void {
    const now = Date.now();
    secondFactorWaitsUntil ??= now + (core.secondFactorWaitMs ?? 0);
    if (secondFactorWaitsUntil > now) throw loginDelayed(secondFactorWaitsUntil - now);
  }

  return createRouterTransport((router) => {
    const { service } = router;
    serveProjects(router, browser, core);
    service(SetupService, {
      getSetupState: () => {
        throw apiError(Code.NotFound, "SETUP_CLOSED");
      },
    });
    service(AuthService, {
      getSession: () => {
        requireSession(browser);
        return {
          session: {
            accountId: "acc_grace",
            accountKind: AccountKind.MEMBER,
            name: grace.name,
            email: grace.email,
            expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
          },
        };
      },
      logout: () => {
        browser.hasSession = false;
        return {};
      },
      beginPasskey: () => {
        if (beginPasskeyFailed < (core.beginPasskeyFailures ?? 0)) {
          beginPasskeyFailed += 1;
          throw new ConnectError("unavailable", Code.Unavailable);
        }
        issued += 1;
        const challengeId = `5f0c2b1e-8d3a-4c57-9e21-${String(issued).padStart(12, "0")}`;
        const challenge = `challenge-${issued}`;
        ceremonies.set(challengeId, { challenge, issuedAt: Date.now() });
        return {
          challengeId,
          requestOptionsJson: JSON.stringify({ challenge, userVerification: "required" }),
        };
      },
      finishPasskey: (request) => {
        const ceremony = ceremonies.get(request.challengeId);
        ceremonies.delete(request.challengeId);
        const answered = JSON.parse(request.responseJson || "{}") as {
          response?: { challenge?: string };
        };
        const isValid =
          ceremony !== undefined &&
          Date.now() - ceremony.issuedAt < fiveMinutes &&
          answered.response?.challenge === ceremony.challenge &&
          request.credentialId.join() === grace.passkeyId.join();
        if (!isValid) throw apiError(Code.Unauthenticated, "LOGIN_FAILED");
        browser.hasSession = true;
        return {};
      },
      loginPassword: (request) => {
        const now = Date.now();
        waitsUntil ??= core.waitMs > 0 ? now + core.waitMs : now;
        if (waitsUntil > now) throw loginDelayed(waitsUntil - now);
        if (request.email !== grace.email || request.password !== grace.password) {
          throw apiError(Code.Unauthenticated, "LOGIN_FAILED");
        }
        const challengeId = "9a41d6c2-3f7e-4b18-8c05-e2d7b9a46f31";
        passwordLogins.set(challengeId, { step: "second factor" });
        return { challengeId };
      },
      verifyCode: (request) => {
        requireNoSecondFactorWait();
        const login = passwordLogins.get(request.challengeId);
        if (core.loginTookTooLong || login?.step !== "second factor") {
          throw apiError(Code.FailedPrecondition, "LOGIN_EXPIRED");
        }
        if (request.code !== grace.code) throw apiError(Code.Unauthenticated, "LOGIN_FAILED");
        passwordLogins.delete(request.challengeId);
        browser.hasSession = true;
        return {};
      },
      useRecoveryCode: (request) => {
        requireNoSecondFactorWait();
        const login = passwordLogins.get(request.challengeId);
        if (core.loginTookTooLong || login?.step !== "second factor") {
          throw apiError(Code.FailedPrecondition, "LOGIN_EXPIRED");
        }
        if (request.recoveryCode !== grace.recoveryCode) {
          throw apiError(Code.Unauthenticated, "LOGIN_FAILED");
        }
        login.step = "new authenticator";
        return {
          key: newAuthenticator.key,
          otpauthUri: `otpauth://totp/Konfidence:grace%40example.com?secret=${newAuthenticator.key}&issuer=Konfidence`,
        };
      },
      confirmAuthenticator: (request) => {
        const login = passwordLogins.get(request.challengeId);
        if (login?.step !== "new authenticator") {
          throw apiError(Code.FailedPrecondition, "LOGIN_EXPIRED");
        }
        if (request.code !== newAuthenticator.code) {
          throw apiError(Code.FailedPrecondition, "NEW_AUTHENTICATOR_CODE_INVALID");
        }
        passwordLogins.delete(request.challengeId);
        browser.hasSession = true;
        return { recoveryCodes: newAuthenticator.recoveryCodes };
      },
    });
    service(MemberService, {
      listMyOrganisations: () => {
        requireSession(browser);
        return { organisations: [acme] };
      },
    });
  });
}

// The passkey of Grace, answering the challenge that the page passed to the browser.
function graceCredential(publicKey: { challenge?: unknown }) {
  return {
    rawId: grace.passkeyId.slice().buffer,
    toJSON: () => ({
      id: "grace-passkey",
      type: "public-key",
      response: { challenge: publicKey.challenge },
    }),
  };
}

// A browser with passkeys. The autofill of the e-mail field waits until the person picks the
// passkey, or until the page ends it. The dialog of the button returns the passkey at once.
type Autofill = { pick: () => void; isWaiting: () => boolean };

function browserWithPasskeys(): Autofill {
  let waiting:
    { resolve: (credential: unknown) => void; publicKey: { challenge?: unknown } } | undefined;
  vi.stubGlobal("PublicKeyCredential", {
    parseCreationOptionsFromJSON: (options: unknown) => options,
    parseRequestOptionsFromJSON: (options: unknown) => options,
    isConditionalMediationAvailable: async () => true,
  });
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: {
      create: async () => null,
      get: (options: {
        mediation?: string;
        signal?: AbortSignal;
        publicKey: { challenge?: unknown };
      }) => {
        if (options.mediation !== "conditional") {
          return Promise.resolve(graceCredential(options.publicKey));
        }
        return new Promise((resolve, reject) => {
          const request = { resolve, publicKey: options.publicKey };
          waiting = request;
          options.signal?.addEventListener("abort", () => {
            if (waiting === request) waiting = undefined;
            reject(new DOMException("The operation was aborted.", "AbortError"));
          });
        });
      },
    },
  });
  return {
    pick: () => {
      if (!waiting) throw new Error("no passkey autofill is waiting");
      const request = waiting;
      waiting = undefined;
      request.resolve(graceCredential(request.publicKey));
    },
    isWaiting: () => waiting !== undefined,
  };
}

// The tab of the login page, which a person can leave in the background.
function tabVisibility(): { hide: () => void; show: () => void } {
  let state: DocumentVisibilityState = "visible";
  Object.defineProperty(document, "visibilityState", { configurable: true, get: () => state });
  Object.defineProperty(document, "hidden", { configurable: true, get: () => state === "hidden" });
  const change = (next: DocumentVisibilityState) => {
    state = next;
    act(() => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
  };
  return { hide: () => change("hidden"), show: () => change("visible") };
}

function close(): void {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
}

function pageText(): string {
  return (document.body.textContent ?? "").replace(/\s+/g, " ");
}

function isDisabled(element: HTMLElement): boolean {
  return (
    (element as HTMLButtonElement).disabled || element.getAttribute("aria-disabled") === "true"
  );
}

function hasTextbox(name: string): boolean {
  try {
    textbox(name);
    return true;
  } catch {
    return false;
  }
}

async function enterAddress(email: string): Promise<void> {
  await eventually(() => textbox("E-mail address"));
  type(textbox("E-mail address"), email);
  act(() => button("Continue").click());
  await eventually(() => textbox("Password"));
}

async function enterPassword(password: string): Promise<void> {
  type(textbox("Password"), password);
  act(() => button("Log in").click());
}

async function reachCodeStep(): Promise<void> {
  await enterAddress(grace.email);
  await enterPassword(grace.password);
  await eventually(() => expect(mainHeading()).toBe("Enter your code"));
}

async function enterCode(field: string, code: string): Promise<void> {
  await eventually(() => textbox(field));
  type(textbox(field), code);
  act(() => button("Log in").click());
}

// Acme Robotics has no project yet, and Grace may create one, so her landing is the full screen
// that creates the first project (web spec §9d).
const landingWithoutProjects = "Create the first project of Acme Robotics";

async function expectLandingOfAcme(history: RouterHistory): Promise<void> {
  await eventually(() => expect(pageText()).toContain(landingWithoutProjects));
  expect(history.location.pathname).toBe(`/${acme.slug}`);
}

async function expectApplicationsOf(history: RouterHistory, project: Project): Promise<void> {
  await eventually(() =>
    expect(history.location.pathname).toBe(
      `/${acme.slug}/projects/${segmentOf(project)}/applications`,
    ),
  );
  await eventually(() => expect(pageText()).toContain("No applications"));
}

describe("the login of a member", () => {
  let autofill: Autofill;

  beforeEach(() => {
    autofill = browserWithPasskeys();
    tabVisibility();
  });

  afterEach(() => {
    close();
    vi.useRealTimers();
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, "credentials");
    Reflect.deleteProperty(document, "visibilityState");
    Reflect.deleteProperty(document, "hidden");
  });

  it("shows the password field for a known and an unknown address alike", async () => {
    const seen: string[] = [];
    for (const email of [grace.email, "nobody@example.com"]) {
      const browser: Browser = { hasSession: false };
      open("/login", memberInstallation(browser, { waitMs: 0, loginTookTooLong: false }));

      await enterAddress(email);

      expect(textbox("Password").value).toBe("");
      expect(pageText()).toContain(email);
      expect(button("Use another address")).toBeDefined();
      seen.push(pageText().replaceAll(email, "<address>"));
      close();
    }
    expect(seen[1]).toBe(seen[0]);
  });

  it("opens the landing of the organisation after the password and the code", async () => {
    const browser: Browser = { hasSession: false };
    const history = open(
      "/login",
      memberInstallation(browser, { waitMs: 0, loginTookTooLong: false }),
    );

    await reachCodeStep();
    await enterCode("Code", grace.code);

    await expectLandingOfAcme(history);
  });

  it("lets a member with a recovery code add a new authenticator and see new codes before the landing of the organisation opens", async () => {
    const browser: Browser = { hasSession: false };
    const history = open(
      "/login",
      memberInstallation(browser, { waitMs: 0, loginTookTooLong: false }),
    );

    await reachCodeStep();
    act(() => button("Use a recovery code").click());
    await eventually(() => expect(mainHeading()).toBe("Enter a recovery code"));
    await enterCode("Recovery code", grace.recoveryCode);

    await eventually(() => expect(mainHeading()).toBe("Add an authenticator app"));
    type(textbox("Code"), newAuthenticator.code);
    act(() => button("Continue").click());

    await eventually(() => expect(mainHeading()).toBe("Save your recovery codes"));
    for (const code of newAuthenticator.recoveryCodes) expect(pageText()).toContain(code);
    act(() => button("I saved the codes").click());

    await expectLandingOfAcme(history);
  });

  it("opens the Applications page of the last project of a member who logs in after working in it", async () => {
    const browser: Browser = { hasSession: false };
    const history = open(
      "/login",
      memberInstallation(browser, {
        waitMs: 0,
        loginTookTooLong: false,
        projects: [billing, payments],
        lastProjectId: payments.id,
      }),
    );

    await reachCodeStep();
    await enterCode("Code", grace.code);

    await expectApplicationsOf(history, payments);
  });

  it("keeps the button disabled while it counts down the wait, and logs in after it", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const browser: Browser = { hasSession: false };
    const core: Core = { waitMs: 3000, loginTookTooLong: false };
    open("/login", memberInstallation(browser, core));

    await enterAddress(grace.email);
    await enterPassword(grace.password);

    await eventually(() =>
      expect(pageText()).toContain("Too many attempts. Try again in 3 seconds."),
    );
    expect(isDisabled(button("Log in"))).toBe(true);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    await eventually(() =>
      expect(pageText()).toContain("Too many attempts. Try again in 2 seconds."),
    );
    expect(isDisabled(button("Log in"))).toBe(true);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(2500);
    });
    await eventually(() => expect(isDisabled(button("Log in"))).toBe(false));
    await enterPassword(grace.password);
    await eventually(() => expect(mainHeading()).toBe("Enter your code"));
  });

  it.each([
    { step: "code", field: "Code", value: grace.code, next: landingWithoutProjects },
    {
      step: "recovery code",
      field: "Recovery code",
      value: grace.recoveryCode,
      next: "Add an authenticator app",
    },
  ])(
    "keeps the button disabled while it counts down the wait after a $step, and accepts the $step after it",
    async ({ step, field, value, next }) => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
      const browser: Browser = { hasSession: false };
      const core: Core = { waitMs: 0, loginTookTooLong: false, secondFactorWaitMs: 3000 };
      open("/login", memberInstallation(browser, core));
      await reachCodeStep();
      if (step === "recovery code") {
        act(() => button("Use a recovery code").click());
        await eventually(() => expect(mainHeading()).toBe("Enter a recovery code"));
      }

      await enterCode(field, value);

      await eventually(() =>
        expect(pageText()).toContain("Too many attempts. Try again in 3 seconds."),
      );
      expect(pageText()).not.toContain("Login failed. Try again.");
      expect(isDisabled(button("Log in"))).toBe(true);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1000);
      });
      await eventually(() =>
        expect(pageText()).toContain("Too many attempts. Try again in 2 seconds."),
      );
      expect(isDisabled(button("Log in"))).toBe(true);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(2500);
      });
      await eventually(() => expect(isDisabled(button("Log in"))).toBe(false));
      await enterCode(field, value);
      await eventually(() => expect(pageText()).toContain(next));
    },
  );

  it("starts again at the e-mail step and says why when the login took too long", async () => {
    const browser: Browser = { hasSession: false };
    const core: Core = { waitMs: 0, loginTookTooLong: false };
    const history = open("/login", memberInstallation(browser, core));

    await reachCodeStep();
    core.loginTookTooLong = true;
    await enterCode("Code", grace.code);

    await eventually(() => expect(pageText()).toContain("The login took too long. Start again."));
    expect(hasTextbox("E-mail address")).toBe(true);
    expect(hasTextbox("Password")).toBe(false);
    expect(browser.hasSession).toBe(false);
    expect(history.location.pathname).toBe("/login");
  });

  it.each([
    {
      failure: "a wrong password",
      step: "Log in",
      field: "Password",
      fail: async () => {
        await enterAddress(grace.email);
        await enterPassword("kettle harbour violet 43");
      },
    },
    {
      failure: "a wrong code",
      step: "Enter your code",
      field: "Code",
      fail: async () => {
        await reachCodeStep();
        await enterCode("Code", "492040");
      },
    },
    {
      failure: "a wrong recovery code",
      step: "Enter a recovery code",
      field: "Recovery code",
      fail: async () => {
        await reachCodeStep();
        act(() => button("Use a recovery code").click());
        await enterCode("Recovery code", "h7k3-m9qq");
      },
    },
  ])(
    "keeps the person logged out after $failure and shows one message that names no cause",
    async ({ step, field, fail }) => {
      const browser: Browser = { hasSession: false };
      const history = open(
        "/login",
        memberInstallation(browser, { waitMs: 0, loginTookTooLong: false }),
      );

      await fail();

      await eventually(() => expect(alerts()).toEqual(["Login failed. Try again."]));
      expect(mainHeading()).toBe(step);
      expect(textbox(field).value).toBe("");
      expect(browser.hasSession).toBe(false);
      expect(history.location.pathname).toBe("/login");
    },
  );

  it("lands a member who picks the passkey from the autofill as the button does", async () => {
    const browser: Browser = { hasSession: false };
    const history = open(
      "/login",
      memberInstallation(browser, { waitMs: 0, loginTookTooLong: false }),
    );

    await eventually(() => expect(autofill.isWaiting()).toBe(true));
    act(() => autofill.pick());

    await expectLandingOfAcme(history);
  });

  it("still logs in with the passkey from the autofill after the page stayed open for 6 minutes", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const browser: Browser = { hasSession: false };
    const history = open(
      "/login",
      memberInstallation(browser, { waitMs: 0, loginTookTooLong: false }),
    );
    await eventually(() => expect(autofill.isWaiting()).toBe(true));

    await act(async () => {
      await vi.advanceTimersByTimeAsync(6 * 60 * 1000);
    });
    await eventually(() => expect(autofill.isWaiting()).toBe(true));
    act(() => autofill.pick());

    await expectLandingOfAcme(history);
  });

  it("offers the passkey from the autofill again after the first request failed", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const browser: Browser = { hasSession: false };
    const history = open(
      "/login",
      memberInstallation(browser, {
        waitMs: 0,
        loginTookTooLong: false,
        beginPasskeyFailures: 1,
      }),
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(autofill.isWaiting()).toBe(false);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(4 * 60 * 1000);
    });
    await eventually(() => expect(autofill.isWaiting()).toBe(true));
    act(() => autofill.pick());

    await expectLandingOfAcme(history);
  });

  it("still logs in with the passkey from the autofill when the tab comes back after 6 minutes", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const tab = tabVisibility();
    const browser: Browser = { hasSession: false };
    const history = open(
      "/login",
      memberInstallation(browser, { waitMs: 0, loginTookTooLong: false }),
    );
    await eventually(() => expect(autofill.isWaiting()).toBe(true));

    tab.hide();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6 * 60 * 1000);
    });
    tab.show();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    await eventually(() => expect(autofill.isWaiting()).toBe(true));
    act(() => autofill.pick());

    await expectLandingOfAcme(history);
  });
});
