import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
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

const acme = { id: "org_01kcp5w0g0e8r9v2m4t6x8z0a1", name: "Acme", slug: "acme" };

const checkoutApi = {
  id: "prj_01kcp5w0g0e8r9v2m4t6x8z0p1",
  organisationId: acme.id,
  name: "Checkout API",
  description: "Payments of the web shop",
  etag: "3",
};

// The permissions of a Project owner on their project (access spec §6).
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

// The calls of the shell of every page after login, with those of the project layout (web spec §9i).
const shellCalls = [
  "ListMyOrganisations",
  "GetSession",
  "GetMyAccess",
  "ListProjects",
  "GetProject",
  "MarkProjectVisited",
];

type Installation = { transport: Transport; sent: string[] };

// A member of Acme without any role, or the Project owner of Checkout API.
function installation(person: "without a role" | "project owner"): Installation {
  const sent: string[] = [];
  const projects = person === "project owner" ? [checkoutApi] : [];
  const readable = (organisationId: string, projectId: string) => {
    const found = projects.find((project) => project.id === projectId);
    if (!found || organisationId !== acme.id) throw apiError(Code.NotFound, "NOT_FOUND");
    return found;
  };

  const transport = createRouterTransport(
    ({ service }) => {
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
          if (request.projectId === "") return { permissions: [], canInvite: false };
          readable(request.organisationId, request.projectId);
          return { permissions: projectOwner, canInvite: false };
        },
      });
      service(ProjectService, {
        listProjects: () => ({ projects, totalSize: projects.length }),
        getProject: (request) => ({
          project: readable(request.organisationId, request.projectId),
        }),
        getLandingProject: () => (projects[0] ? { project: projects[0] } : {}),
        markProjectVisited: (request) => {
          readable(request.organisationId, request.projectId);
          return {};
        },
      });
    },
    {
      transport: {
        interceptors: [
          (next) => async (request) => {
            sent.push(request.method.name);
            return next(request);
          },
        ],
      },
    },
  );
  return { transport, sent };
}

let root: Root | undefined;

function open(url: string, transport: Transport): void {
  const history = createMemoryHistory({ initialEntries: [url] });
  const container = document.createElement("div");
  document.body.append(container);
  act(() => {
    root = createRoot(container);
    root.render(<App transport={transport} history={history} />);
  });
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

// The text of the canvas below the heading and the breadcrumbs. An inactive page has none.
function canvasText(): string | undefined {
  const main = document.querySelector("main");
  if (!main) return undefined;
  const canvas = main.cloneNode(true) as HTMLElement;
  for (const frame of canvas.querySelectorAll('h1, nav, [aria-label="Breadcrumbs"]'))
    frame.remove();
  return (canvas.textContent ?? "").trim();
}

function heading(): string | undefined {
  return document.querySelector("main h1")?.textContent?.trim();
}

function pageText(): string {
  return document.body.textContent ?? "";
}

// The names of every button and link, because a person presses both alike.
function actions(): string[] {
  return Array.from(
    document.querySelectorAll<HTMLElement>('button, a, [role="button"], [role="link"]'),
    (candidate) => (candidate.getAttribute("aria-label") ?? candidate.textContent ?? "").trim(),
  );
}

describe("the shell of an organisation", () => {
  afterEach(close);

  it("shows a member without any role who opens the organisation that nothing is shared with them yet, without a sidebar", async () => {
    open("/acme", installation("without a role").transport);

    await eventually(() => expect(pageText()).toContain("Nothing is shared with you yet"));
    expect(pageText()).toContain("Acme");
    expect(actions()).not.toContain("Applications");
    expect(actions()).not.toContain("Project settings");
    expect(pageText()).not.toContain("Fleet");
    expect(pageText()).not.toContain("Insights");
  });

  it.each([
    ["fleet/overview", "Overview"],
    ["fleet/landscapes", "Landscapes"],
    ["fleet/landscape-groups", "Landscape groups"],
    ["insights/metrics", "Metrics"],
    ["insights/audit", "Audit"],
  ])(
    "shows a person who opens %s of a project an empty canvas in the project layout, and sends no request beyond the shell",
    async (section, title) => {
      const { transport, sent } = installation("project owner");
      open(`/acme/projects/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0p1/${section}`, transport);

      await eventually(() => expect(actions()).toContain("Project settings"));
      await wait(300);

      expect(heading()).toBe(title);
      expect(canvasText()).toBe("");
      expect(sent.filter((method) => !shellCalls.includes(method))).toEqual([]);
    },
  );

  it.each([
    ["settings/repositories", "Repositories and credentials"],
    ["settings/values", "Values"],
    ["settings/registries", "Registries"],
    ["settings/bundle-store", "Bundle store"],
    ["settings/workload-identity", "Workload identity"],
  ])(
    "shows a person who opens %s of a project an empty canvas in the project settings, and sends no request beyond the shell",
    async (section, title) => {
      const { transport, sent } = installation("project owner");
      open(`/acme/projects/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0p1/${section}`, transport);

      await eventually(() => expect(actions()).toContain("General"));
      await eventually(() => expect(actions()).toContain("People"));
      await wait(300);

      expect(heading()).toBe(title);
      expect(canvasText()).toBe("");
      expect(sent.filter((method) => !shellCalls.includes(method))).toEqual([]);
    },
  );
});
