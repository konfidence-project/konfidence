import { readFileSync } from "node:fs";
import { join } from "node:path";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { App } from "../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const webRoot = join(import.meta.dirname, "../..");

let root: Root | undefined;

function apiError(code: Code, reason: string): ConnectError {
  return new ConnectError(reason, code, undefined, [
    { desc: ErrorInfoSchema, value: { reason, domain: "konfidence.cloud" } },
  ]);
}

const acme = { id: "org_01kcp5w0g0e8r9v2m4t6x8z0a1", name: "Acme", slug: "acme" };
const checkoutApi = {
  id: "prj_01kcp5w0g0e8r9v2m4t6x8z0p1",
  organisationId: acme.id,
  name: "Checkout API",
  description: "Payments of the web shop",
  etag: "1",
};

// A Developer of Checkout API in Acme (access spec §6).
function installation(): Transport {
  return createRouterTransport(({ service }) => {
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
    service(RoleService, {
      getMyAccess: (request) => ({
        permissions: request.projectId === "" ? [] : ["project.read", "application.read"],
        canInvite: false,
      }),
    });
    service(ProjectService, {
      listProjects: () => ({ projects: [checkoutApi], totalSize: 1 }),
      getProject: () => ({ project: checkoutApi }),
      getLandingProject: () => ({ project: checkoutApi }),
      markProjectVisited: () => ({}),
    });
  });
}

// The top bar of a project page holds the avatar that opens the user menu (web spec §5c).
async function openShell(): Promise<void> {
  const history = createMemoryHistory({
    initialEntries: ["/acme/projects/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0p1/applications"],
  });
  const container = document.createElement("div");
  document.body.append(container);
  act(() => {
    root = createRoot(container);
    root.render(<App transport={installation()} history={history} />);
  });
  await eventually(() => byRole('button, [role="button"]', "User menu"));
}

function closeShell(): void {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
}

// A reload drops the document and keeps the storage. Before the first paint, a browser runs
// only the blocking scripts in the head of index.html, so nothing else may set the theme here.
function reloadUntilFirstPaint(): void {
  closeShell();
  document.documentElement.removeAttribute("data-theme");

  const html = readFileSync(join(webRoot, "index.html"), "utf8");
  const page = new DOMParser().parseFromString(html, "text/html");
  const blocking = page.head.querySelectorAll(
    'script[src]:not([type="module"]):not([async]):not([defer])',
  );
  for (const script of blocking) {
    const source = readFileSync(join(webRoot, "public", script.getAttribute("src") ?? ""), "utf8");
    // Indirect eval runs the source in the global scope, as a classic script does.
    (0, eval)(source);
  }
}

// jsdom computes no theme colours. The attribute decides them, and without it the page
// follows the system (web spec §5a).
function forcedTheme(): string | null {
  return document.documentElement.getAttribute("data-theme");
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

function accessibleName(element: HTMLElement): string {
  const label = element.getAttribute("aria-label");
  const labelledBy = element.getAttribute("aria-labelledby");
  if (labelledBy) {
    return labelledBy
      .split(/\s+/)
      .map((id) => document.getElementById(id))
      .map((part) => (part === element && label ? label : (part?.textContent ?? "")))
      .join(" ")
      .trim();
  }
  return (label ?? element.textContent ?? "").trim();
}

function byRole(selector: string, name: string): HTMLElement {
  const found = Array.from(document.querySelectorAll<HTMLElement>(selector)).find(
    (candidate) => accessibleName(candidate) === name,
  );
  if (!found) throw new Error(`nothing named ${name} matches ${selector}`);
  return found;
}

async function pickTheme(name: "System" | "Light" | "Dark"): Promise<void> {
  act(() => byRole('button, [role="button"]', "User menu").click());
  await eventually(() => byRole('[role="menuitemradio"]', name));
  act(() => byRole('[role="menuitemradio"]', name).click());
}

function forgetThemeChoice(): void {
  localStorage.clear();
  document.documentElement.removeAttribute("data-theme");
}

describe("the theme choice in the user menu", () => {
  beforeEach(forgetThemeChoice);

  afterEach(() => {
    closeShell();
    forgetThemeChoice();
  });

  it("keeps the page dark from its first paint for a person who picks the dark theme and reloads", async () => {
    await openShell();
    await pickTheme("Dark");
    await eventually(() => expect(forcedTheme()).toBe("dark"));

    reloadUntilFirstPaint();

    expect(forcedTheme()).toBe("dark");
  });

  it("follows the system again for a person who goes back from the dark theme to the theme of the system and reloads", async () => {
    await openShell();
    await pickTheme("Dark");
    await eventually(() => expect(forcedTheme()).toBe("dark"));
    await eventually(() => expect(document.querySelector('[role="menu"]')).toBeNull());

    await pickTheme("System");
    await eventually(() => expect(forcedTheme()).toBeNull());
    reloadUntilFirstPaint();

    expect(forcedTheme()).toBeNull();
  });
});
