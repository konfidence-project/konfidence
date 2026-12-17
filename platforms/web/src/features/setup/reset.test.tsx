import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { SetupPhase, SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import {
  LinkKind,
  SuperadminService,
} from "kden-api/konfidence/superadmin/v1alpha1/superadmin_service_pb";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "../../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// A token has 43 characters of base64url (setup spec §5).
const token = "Q2xhaW1lZC1ieS1ub2JvZHktYmVmb3JlLXRoZS1zZXR";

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

// An installation after the setup, in which exactly one reset link works, or none.
function installation(liveToken?: string): Transport {
  const browser: Browser = { hasSession: false };
  function requireLiveLink(sent: string): void {
    if (sent !== liveToken) throw apiError(Code.FailedPrecondition, "SUPERADMIN_LINK_INVALID");
  }
  return createRouterTransport(({ service }) => {
    service(SetupService, {
      getSetupState: () => {
        throw apiError(Code.NotFound, "SETUP_CLOSED");
      },
    });
    service(SuperadminService, {
      checkLink: (request) => {
        requireLiveLink(request.token);
        return { kind: LinkKind.RESET, email: "ada@example.com" };
      },
      beginReset: (request) => {
        requireLiveLink(request.token);
        return { creationOptionsJson: "{}" };
      },
      finishReset: (request) => {
        requireLiveLink(request.token);
        browser.hasSession = true;
        return {};
      },
    });
    service(AuthService, { getSession: () => sessionOf(browser) });
    service(OrganisationService, {
      listOrganisations: () => {
        requireSession(browser);
        return { organisations: [], totalSize: 0 };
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

function pageText(): string {
  return document.body.textContent ?? "";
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

function button(name: string): HTMLButtonElement {
  const found = Array.from(
    document.querySelectorAll<HTMLButtonElement>('button, [role="button"]'),
  ).find((candidate) => accessibleName(candidate) === name);
  if (!found) throw new Error(`no button named ${name}`);
  return found;
}

describe("the reset page", () => {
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
        get: async () => null,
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

  it("names the address of a superadmin who replaces a lost passkey, and opens the list of organisations afterwards", async () => {
    const history = open(`/reset#${token}`, installation(token));

    await eventually(() => expect(mainHeading()).toBe("Create a new passkey"));
    await eventually(() => expect(pageText()).toContain("For the superadmin ada@example.com."));
    act(() => button("Create passkey").click());

    await eventually(() => expect(mainHeading()).toBe("Organisations"));
    expect(history.location.pathname).toBe("/admin/organisations");
  });

  it.each([
    ["a used or expired reset link", `/reset#${token}`],
    ["the reset page without a link", "/reset"],
  ])("names both ways to a new link to a person who opens %s", async (_, address) => {
    open(address, installation());

    await eventually(() => expect(mainHeading()).toBe("This link does not work"));
    expect(pageText()).toContain("Ask another superadmin for a new one");
    expect(pageText()).toContain("konfidence superadmin reset");
  });
});
