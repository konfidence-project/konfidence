import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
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
