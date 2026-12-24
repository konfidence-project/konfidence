import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { createMemoryHistory } from "@tanstack/react-router";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import {
  ConnectionMode,
  EnrolmentState,
  LandscapeService,
} from "kden-api/konfidence/landscape/v1alpha1/landscape_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it } from "vitest";
import { App } from "../../App";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const organisationId = "org_01kcp5w0g0e8r9v2m4t6x8z0a1";
const projectId = "prj_01kcp5w0g0e8r9v2m4t6x8z0p1";
const path = "/acme/projects/payments-01kcp5w0g0e8r9v2m4t6x8z0p1/fleet/landscapes";
let root: Root | undefined;

function open(options: { count?: number; fail?: boolean; redacted?: boolean } = {}) {
  const requests: { organisationId: string; pageToken: string }[] = [];
  const transport = createRouterTransport(({ service }) => {
    service(AuthService, {
      getSession: () => ({
        session: {
          accountId: "acc_01kcp5w0g0e8r9v2m4t6x8z0f6",
          accountKind: AccountKind.MEMBER,
          name: "Ada Lovelace",
          email: "ada@acme.example",
          expireTime: timestampFromDate(new Date(Date.now() + 3600000)),
        },
      }),
    });
    service(MemberService, {
      listMyOrganisations: () => ({
        organisations: [{ id: organisationId, name: "Acme", slug: "acme" }],
      }),
    });
    service(RoleService, {
      getMyAccess: () => ({ permissions: ["project.read", "landscape.read"] }),
    });
    service(ProjectService, {
      listProjects: () => ({
        projects: [{ id: projectId, organisationId, name: "Payments" }],
      }),
      getProject: () => ({ project: { id: projectId, organisationId, name: "Payments" } }),
      markProjectVisited: () => ({}),
    });
    service(LandscapeService, {
      listLandscapes: (request) => {
        requests.push({ organisationId: request.organisationId, pageToken: request.pageToken });
        if (options.fail) throw new ConnectError("Unavailable", Code.Unavailable);
        const start = request.pageToken === "" ? 0 : 25;
        const count = options.count ?? 26;
        return {
          landscapes: Array.from({ length: Math.min(25, count - start) }, (_, index) => ({
            id: `lsc_${String(start + index).padStart(26, "0")}`,
            name: `landscape-${start + index + 1}`,
            labels: { region: "eu" },
            connectionMode: options.redacted ? ConnectionMode.UNSPECIFIED : ConnectionMode.ONLINE,
            enrolmentState: options.redacted
              ? EnrolmentState.UNSPECIFIED
              : index === 0 && start === 0
                ? EnrolmentState.PENDING
                : EnrolmentState.ENROLLED,
          })),
          totalSize: count,
          nextPageToken: start + 25 < count ? "second" : "",
        };
      },
    });
  });
  const container = document.createElement("div");
  document.body.append(container);
  act(() => {
    root = createRoot(container);
    root.render(
      <App transport={transport} history={createMemoryHistory({ initialEntries: [path] })} />,
    );
  });
  return requests;
}

async function eventually(check: () => void): Promise<void> {
  const deadline = Date.now() + 3000;
  for (;;) {
    try {
      check();
      return;
    } catch (error) {
      if (Date.now() > deadline) throw error;
    }
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 10));
    });
  }
}

afterEach(() => {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
});

describe("Fleet landscapes", () => {
  it("lists organisation landscapes over API pages without pairing actions", async () => {
    const requests = open();
    await eventually(() => expect(document.body.textContent).toContain("landscape-1"));
    expect(document.querySelectorAll('table[aria-label="Landscapes"] tbody tr')).toHaveLength(25);
    expect(document.body.textContent).toContain("region=eu");
    expect(document.body.textContent).toContain("Online");
    expect(document.body.textContent).toContain("Pending");
    expect(document.body.textContent).toContain("Enrolled");
    expect(document.body.textContent).not.toContain("Open deploy");
    expect(document.body.textContent).toContain("1–25 of 26");
    expect(
      Array.from(document.querySelectorAll("button")).map((button) => button.textContent),
    ).not.toContain("Enrol");
    const next = Array.from(document.querySelectorAll("button")).find(
      (button) => button.textContent === "Next",
    );
    expect(next).toBeDefined();
    await act(async () => next?.click());
    await eventually(() => expect(document.body.textContent).toContain("landscape-26"));
    expect(document.body.textContent).toContain("26–26 of 26");
    expect(requests).toEqual([
      { organisationId, pageToken: "" },
      { organisationId, pageToken: "second" },
    ]);
  });

  it("shows an empty state and a retryable error", async () => {
    open({ count: 0 });
    await eventually(() => expect(document.body.textContent).toContain("No landscapes yet"));
  });

  it("does not infer connection or enrolment state from redacted list entries", async () => {
    open({ count: 1, redacted: true });
    await eventually(() => expect(document.body.textContent).toContain("landscape-1"));
    const cells = document.querySelectorAll('table[aria-label="Landscapes"] tbody td');
    expect(cells[2]?.textContent).toContain("—");
    expect(cells[3]?.textContent).toContain("—");
    expect(document.body.textContent).not.toContain("Pending");
    expect(document.body.textContent).not.toContain("Enrolled");
  });

  it("shows a retry on failure", async () => {
    open({ fail: true });
    await eventually(() =>
      expect(document.body.textContent).toContain("The landscapes could not be loaded."),
    );
    expect(document.body.textContent).toContain("Try again");
  });
});
