import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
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

  it("shows no error to the first administrator who opens an invite", async () => {
    open(`/invite#${"x".repeat(43)}`, installationAfterSetup({ hasSession: false }));

    await eventually(() => expect(document.querySelector("main")).not.toBeNull());
    expect(document.body.textContent).not.toMatch(/not found|went wrong|does not work/i);
  });

  it("leads a superadmin with a live session who opens / after the setup to the list of organisations", async () => {
    const history = open("/", installationAfterSetup({ hasSession: true }));

    await eventually(() => expect(mainHeading()).toBe("Organisations"));
    expect(history.location.pathname).toBe("/admin/organisations");
  });
});
