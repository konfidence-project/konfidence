import type { JsonObject } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import {
  ApplicationService,
  SourceKind,
  SourceRole,
} from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import {
  DeployMode,
  LandscapeService,
} from "kden-api/konfidence/landscape/v1alpha1/landscape_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { RepositoryService } from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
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
const shopId = "prj_01kcp5w0g0e8r9v2m4t6x8z0p1";
const checkoutId = "app_01kcp5w0g0e8r9v2m4t6x8z0c1";
const repositoryId = "rep_01kcp5w0g0e8r9v2m4t6x8z0r1";
const applicationsPath = "/acme/projects/web-shop-01kcp5w0g0e8r9v2m4t6x8z0p1/applications";

// The permissions of the built-in role Developer (access spec §6).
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

type Labels = Record<string, string>;
type StoredLandscape = { id: string; name: string; labels: Labels };
type StoredGroup = { id: string; name: string; selector: Labels };
type StoredRing = { name: string; groupIds: string[]; landscapeIds: string[] };
type StoredEdge = { from: string; to: string };
type StoredDraft = { step: number; body: JsonObject };
type StoredApplication = {
  name: string;
  description: string;
  rings: StoredRing[];
  edges: StoredEdge[];
  version: number;
};

function landscape(number: number, name: string, labels: Labels): StoredLandscape {
  return { id: `lsc_01kcp5w0g0e8r9v2m4t6x8z0${String(number).padStart(2, "0")}`, name, labels };
}

function group(number: number, name: string, selector: Labels): StoredGroup {
  return { id: `lsg_01kcp5w0g0e8r9v2m4t6x8z0${String(number).padStart(2, "0")}`, name, selector };
}

function ring(name: string, ...groups: StoredGroup[]): StoredRing {
  return { name, groupIds: groups.map((held) => held.id), landscapeIds: [] };
}

// The draft of checkout-api in the shape of web spec §9l.1, with its sources filled in.
function draftOfCheckout(
  step: number,
  rings: StoredRing[] = [],
  edges: StoredEdge[] = [],
): StoredDraft {
  return {
    step,
    body: {
      version: 1,
      application: { name: "checkout-api", description: "Card checkout for the EU shops" },
      sources: [
        {
          role: "CHART",
          url: "https://github.com/acme/checkout-api",
          repositoryId,
          credentialId: "",
          ref: { kind: "BRANCH", value: "main" },
          paths: ["deploy/chart"],
        },
      ],
      landscapes: { groupIds: [], landscapeIds: [] },
      graph: { rings, edges },
    },
  };
}

type Core = {
  landscapes?: StoredLandscape[];
  // Landscapes that the core serves on a second page, after the first page of `landscapes`.
  secondPage?: StoredLandscape[];
  groups?: StoredGroup[];
  draft?: StoredDraft;
  application?: StoredApplication;
};

// The organisation Acme with the project "Web Shop", and a Developer of that project logged in.
// Saves change `core`, so a test reads there what the core holds.
function transportOf(core: Core): Transport {
  const project = {
    id: shopId,
    organisationId: acme.id,
    name: "Web Shop",
    description: "",
    etag: "1",
  };
  const inAcme = (organisationId: string) => {
    if (organisationId !== acme.id) throw apiError(Code.NotFound, "NOT_FOUND");
  };
  const inShop = (organisationId: string, projectId: string) => {
    inAcme(organisationId);
    if (projectId !== shopId) throw apiError(Code.NotFound, "NOT_FOUND");
  };
  const draftMessage = () => (core.draft ? { draft: core.draft } : {});
  const applicationMessage = (stored: StoredApplication) => ({
    id: checkoutId,
    projectId: shopId,
    name: stored.name,
    description: stored.description,
    sources: [
      {
        role: SourceRole.CHART,
        kind: SourceKind.GIT,
        repositoryId,
        ref: { case: "branch" as const, value: "main" },
        paths: ["deploy/chart"],
      },
    ],
    graph: {
      rings: stored.rings.map((held) => ({
        name: held.name,
        landscapeGroupIds: held.groupIds,
        landscapeIds: held.landscapeIds,
      })),
      edges: stored.edges.map((edge) => ({ fromRing: edge.from, toRing: edge.to })),
    },
    createTime: timestampFromDate(new Date("2026-12-01T09:30:00Z")),
    etag: String(stored.version),
  });
  const storedApplication = (id: string) => {
    if (!core.application || id !== checkoutId) throw apiError(Code.NotFound, "NOT_FOUND");
    return core.application;
  };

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
    });
    service(MemberService, { listMyOrganisations: () => ({ organisations: [acme] }) });
    service(OrganisationService, {
      getOrganisationBySlug: () => {
        throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
      },
    });
    service(RoleService, {
      getMyAccess: (request) => {
        inAcme(request.organisationId);
        return { permissions: request.projectId === shopId ? developer : [], canInvite: false };
      },
    });
    service(ProjectService, {
      listProjects: () => ({ projects: [project], totalSize: 1 }),
      getProject: (request) => {
        inShop(request.organisationId, request.projectId);
        return { project };
      },
      getLandingProject: () => ({ project }),
      markProjectVisited: () => ({}),
    });
    service(RepositoryService, {
      listRepositories: () => ({
        repositories: [
          {
            id: repositoryId,
            projectId: shopId,
            url: "https://github.com/acme/checkout-api",
            etag: "1",
          },
        ],
        totalSize: 1,
      }),
      listCredentials: () => ({}),
    });
    service(LandscapeService, {
      // A Developer reads the name, the labels, and the deploy mode only (landscape spec §5).
      listLandscapes: (request) => {
        inAcme(request.organisationId);
        const onSecondPage = request.pageToken === "page-2";
        const served = onSecondPage ? (core.secondPage ?? []) : (core.landscapes ?? []);
        const landscapes = served.map((stored) => ({
          ...stored,
          organisationId: acme.id,
          deployMode: DeployMode.OPEN_DEPLOY,
        }));
        const nextPageToken = !onSecondPage && core.secondPage ? "page-2" : "";
        const totalSize = (core.landscapes ?? []).length + (core.secondPage ?? []).length;
        return { landscapes, nextPageToken, totalSize };
      },
      // No bridge has enrolled yet, so the core counts no enrolled member.
      listLandscapeGroups: (request) => {
        inAcme(request.organisationId);
        const landscapeGroups = (core.groups ?? []).map((stored) => ({
          ...stored,
          organisationId: acme.id,
          enrolledMemberCount: 0,
          etag: "1",
        }));
        return { landscapeGroups, totalSize: landscapeGroups.length };
      },
    });
    service(ApplicationService, {
      listApplications: (request) => {
        inShop(request.organisationId, request.projectId);
        const applications = core.application ? [applicationMessage(core.application)] : [];
        return { applications, totalSize: applications.length, ...draftMessage() };
      },
      getApplication: (request) => {
        inShop(request.organisationId, request.projectId);
        return { application: applicationMessage(storedApplication(request.applicationId)) };
      },
      updateApplication: (request) => {
        inShop(request.organisationId, request.projectId);
        const stored = storedApplication(request.application?.id ?? "");
        if (request.application?.etag !== String(stored.version)) {
          throw apiError(Code.Aborted, "STALE_ETAG");
        }
        for (const path of request.updateMask?.paths ?? []) {
          if (path === "name") stored.name = request.application.name;
          if (path === "description") stored.description = request.application.description;
        }
        stored.version += 1;
        return { application: applicationMessage(stored) };
      },
      getDraft: (request) => {
        inShop(request.organisationId, request.projectId);
        return draftMessage();
      },
      saveDraft: (request) => {
        inShop(request.organisationId, request.projectId);
        core.draft = { step: request.draft?.step ?? 0, body: request.draft?.body ?? {} };
        return draftMessage();
      },
      discardDraft: (request) => {
        inShop(request.organisationId, request.projectId);
        core.draft = undefined;
        return {};
      },
    });
  });
}

let root: Root | undefined;

function open(url: string, core: Core): RouterHistory {
  const history = createMemoryHistory({ initialEntries: [url] });
  const container = document.createElement("div");
  document.body.append(container);
  act(() => {
    root = createRoot(container);
    root.render(<App transport={transportOf(core)} history={history} />);
  });
  return history;
}

function close(): void {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
}

async function wait(ms: number): Promise<void> {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, ms));
  });
}

async function eventually<T>(check: () => T, timeoutMs = 3000): Promise<T> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    try {
      return check();
    } catch (err) {
      if (Date.now() > deadline) throw err;
    }
    await wait(10);
  }
}

// What a person reads. The options of a closed select stay in the document, but nobody sees them.
function pageText(): string {
  const copy = document.body.cloneNode(true) as HTMLElement;
  for (const hidden of copy.querySelectorAll('select, script, style, [aria-hidden="true"]')) {
    hidden.remove();
  }
  return copy.textContent ?? "";
}

function mainHeading(): string | undefined {
  return document.querySelector("h1")?.textContent?.trim();
}

function labelsOf(element: Element): string[] {
  return (element.getAttribute("aria-labelledby") ?? "")
    .split(/\s+/)
    .filter(Boolean)
    .map((id) => {
      const label = document.getElementById(id);
      return (label?.getAttribute("aria-label") ?? label?.textContent ?? "").trim();
    });
}

function accessibleName(element: Element): string {
  const labelledBy = labelsOf(element).join(" ").trim();
  if (labelledBy) return labelledBy;
  const label = element.getAttribute("aria-label");
  if (label) return label.trim();
  const labels = (element as HTMLInputElement).labels;
  if (labels && labels.length > 0) return (labels[0].textContent ?? "").trim();
  return (element.textContent ?? "").trim();
}

function find(
  selector: string,
  matches: (name: string) => boolean,
  what: string,
  within: ParentNode = document,
): HTMLElement {
  const found = Array.from(within.querySelectorAll<HTMLElement>(selector)).find((element) =>
    matches(accessibleName(element)),
  );
  if (!found) throw new Error(`no ${what}`);
  return found;
}

const buttons = 'button, [role="button"]';

function button(name: string, within?: ParentNode): HTMLElement {
  return find(buttons, (found) => found === name, `button ${name}`, within);
}

function link(name: string): HTMLElement {
  return find('a, [role="link"]', (found) => found === name, `link ${name}`);
}

function checkbox(name: string): HTMLElement {
  const boxes = 'input[type="checkbox"], [role="checkbox"]';
  return find(boxes, (found) => found === name, `checkbox ${name}`);
}

function field(name: string, within?: ParentNode): HTMLInputElement | HTMLTextAreaElement {
  return find("input, textarea", (found) => found === name, `field ${name}`, within) as
    HTMLInputElement | HTMLTextAreaElement;
}

// A ring of the rollout graph is a button that starts with the name of the ring.
function ringButton(name: string): HTMLElement {
  return find(buttons, (found) => found.startsWith(`${name}, `), `ring ${name}`);
}

function ringPanel(name: string): HTMLElement {
  return find('[role="group"], fieldset', (found) => found === `Ring ${name}`, `panel of ${name}`);
}

// The button of a select carries its label next to the value that it shows.
function select(name: string, ringName: string): HTMLElement {
  const found = Array.from(
    ringPanel(ringName).querySelectorAll<HTMLElement>('[aria-haspopup="listbox"]'),
  ).find((opener) => labelsOf(opener).includes(name) || accessibleName(opener) === name);
  if (!found) throw new Error(`no select ${name} for the ring ${ringName}`);
  return found;
}

function option(start: string): HTMLElement {
  return find('[role="option"]', (found) => found.startsWith(start), `option ${start}`);
}

function isDisabled(element: HTMLElement): boolean {
  return element.hasAttribute("disabled") || element.getAttribute("aria-disabled") === "true";
}

function click(element: HTMLElement): void {
  act(() => {
    element.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  });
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

// Moves the focus to a control that the Tab key reaches.
function tabTo(element: HTMLElement): void {
  expect(isDisabled(element)).toBe(false);
  expect(element.tabIndex).toBeGreaterThanOrEqual(0);
  act(() => element.focus());
  expect(document.activeElement).toBe(element);
}

// Presses a key on the focused control. A browser turns Enter on a button into a click, unless
// the page handles the key itself. jsdom leaves that out.
async function pressKey(key: string): Promise<void> {
  const target = document.activeElement ?? document.body;
  const init = { key, code: key, bubbles: true, cancelable: true };
  let handled = false;
  act(() => {
    handled = !target.dispatchEvent(new KeyboardEvent("keydown", init));
  });
  if (!handled && key === "Enter" && target instanceof HTMLButtonElement) click(target);
  act(() => {
    target.dispatchEvent(new KeyboardEvent("keyup", init));
  });
  await wait(0);
}

async function pickWithKeyboard(ringName: string, name: string, choice: string): Promise<void> {
  tabTo(select(name, ringName));
  await pressKey("Enter");
  const wanted = await eventually(() => option(choice));
  // The focus starts on the chosen option, and the arrow keys stop at the end of the list.
  await pressKey("Home");
  for (let i = 0; i < 20 && document.activeElement !== wanted; i++) await pressKey("ArrowDown");
  expect(document.activeElement).toBe(wanted);
  await pressKey("Enter");
  await closeOptions();
}

// A select that takes several values stays open until Escape.
async function closeOptions(): Promise<void> {
  if (document.querySelector('[role="listbox"]')) await pressKey("Escape");
  await eventually(() => expect(document.querySelector('[role="listbox"]')).toBeNull());
}

describe("the landscapes and the rollout graph of an application", () => {
  afterEach(close);

  it("tells a Developer of an organisation without landscapes that an Administrator adds them, and keeps the draft", async () => {
    const core: Core = { draft: draftOfCheckout(3) };
    const history = open(`${applicationsPath}/new/landscapes`, core);

    await eventually(() => expect(pageText()).toContain("No landscapes yet"));
    expect(pageText()).toContain("An Administrator of Acme adds them.");
    expect(isDisabled(button("Continue"))).toBe(true);

    click(link("Applications"));

    await eventually(() => expect(history.location.pathname).toBe(applicationsPath));
    await eventually(() => expect(pageText()).toContain("Draft · step 3 of 5"));
    expect(pageText()).toContain("checkout-api");
  });

  it("counts a landscape once when a Developer picks two landscape groups that share it, and only landscapes that carry every label of a group", async () => {
    open(`${applicationsPath}/new/landscapes`, {
      draft: draftOfCheckout(3),
      landscapes: [
        landscape(2, "shop-paris", { region: "eu", env: "staging" }),
        landscape(3, "shop-ohio", { region: "us", env: "prod", tier: "web" }),
        // Carries env=prod but not tier=web, so production-shops does not hold it.
        landscape(4, "shop-texas", { region: "us", env: "prod" }),
      ],
      // The landscape that both groups share comes on the second page of the core.
      secondPage: [landscape(1, "shop-berlin", { region: "eu", env: "prod", tier: "web" })],
      groups: [
        group(1, "eu-shops", { region: "eu" }),
        group(2, "production-shops", { env: "prod", tier: "web" }),
      ],
    });

    click(await eventually(() => checkbox("eu-shops")));
    click(await eventually(() => checkbox("production-shops")));

    const summary = await eventually(() => {
      const found = Array.from(document.querySelectorAll('[role="status"], output')).find(
        (status) => status.textContent?.includes("2 groups"),
      );
      if (!found) throw new Error("no summary of 2 groups");
      return found;
    });
    expect(summary.textContent).toMatch(/\b3 landscapes/);
  });

  it("lets a Developer connect and rename rings with the keyboard alone, and shows the rings in their order in the review", async () => {
    const eu = group(1, "eu-shops", { region: "eu" });
    const us = group(2, "us-shops", { region: "us" });
    const history = open(`${applicationsPath}/new/rollout-graph`, {
      draft: draftOfCheckout(4, [ring("eu-shops", eu), ring("us-shops", us)]),
      landscapes: [
        landscape(1, "shop-berlin", { region: "eu" }),
        landscape(2, "shop-paris", { region: "eu" }),
        landscape(3, "shop-ohio", { region: "us" }),
        landscape(4, "shop-texas", { region: "us" }),
      ],
      groups: [eu, us],
    });

    tabTo(await eventually(() => ringButton("eu-shops")));
    await pressKey("Enter");
    await eventually(() => ringPanel("eu-shops"));
    await pickWithKeyboard("eu-shops", "Deploys after", "us-shops");

    // Both new names come after the connection, so the review also proves that it survives them.
    tabTo(field("Name", ringPanel("eu-shops")));
    type(field("Name", ringPanel("eu-shops")), "everyone-else");
    tabTo(await eventually(() => ringButton("us-shops")));
    await pressKey("Enter");
    await eventually(() => ringPanel("us-shops"));
    tabTo(field("Name", ringPanel("us-shops")));
    type(field("Name", ringPanel("us-shops")), "first-customers");
    await eventually(() => ringButton("first-customers"));

    tabTo(button("Continue"));
    await pressKey("Enter");

    await eventually(() =>
      expect(history.location.pathname).toBe(`${applicationsPath}/new/review`),
    );
    // The ring that deploys first stands second in the draft, so only the connection orders them.
    await eventually(() => expect(pageText()).toMatch(/first-customers.*everyone-else/s));
    expect(pageText()).not.toContain("start at the same time");
  });

  it("gives the ring of a picked landscape group the name of the group, hyphens included", async () => {
    const history = open(`${applicationsPath}/new/landscapes`, {
      draft: draftOfCheckout(3),
      landscapes: [landscape(1, "shop-berlin", { region: "eu" })],
      groups: [group(1, "eu-", { region: "eu" })],
    });

    click(await eventually(() => checkbox("eu-")));
    click(await eventually(() => button("Continue")));

    await eventually(() =>
      expect(history.location.pathname).toBe(`${applicationsPath}/new/rollout-graph`),
    );
    await eventually(() => ringButton("eu-"));
  });

  it("keeps the other ring, its landscapes, and the connection when a Developer types a new name that passes through the name of the other ring", async () => {
    const eu = group(1, "eu-shops", { region: "eu" });
    const us = group(2, "us-shops", { region: "us" });
    const core: Core = {
      draft: draftOfCheckout(
        4,
        [ring("shop", eu), ring("other", us)],
        [{ from: "shop", to: "other" }],
      ),
      landscapes: [
        landscape(1, "shop-berlin", { region: "eu" }),
        landscape(2, "shop-ohio", { region: "us" }),
      ],
      groups: [eu, us],
    };
    open(`${applicationsPath}/new/rollout-graph`, core);

    click(await eventually(() => ringButton("other")));
    // A person types one key at a time, so the name reads "shop" on the way to "shop-us".
    let shown = "other";
    for (let length = 1; length <= "shop-us".length; length++) {
      const typed = "shop-us".slice(0, length);
      type(await eventually(() => field("Name", ringPanel(shown))), typed);
      shown = typed;
    }

    await eventually(() => {
      expect(accessibleName(ringButton("shop"))).toContain("1 landscape");
      expect(accessibleName(ringButton("shop-us"))).toContain("deploys after shop");
    });
    // The draft that the core holds after the save says the same.
    await eventually(() => {
      const graph = (core.draft?.body as { graph?: unknown } | undefined)?.graph;
      expect(graph).toEqual({
        rings: [
          { name: "shop", groupIds: [eu.id], landscapeIds: [] },
          { name: "shop-us", groupIds: [us.id], landscapeIds: [] },
        ],
        edges: [{ from: "shop", to: "shop-us" }],
      });
    }, 5000);
    // The draft saves 2 s after the last key.
  }, 10_000);

  it("names the landscape group that a Developer took out of its ring, and stays on the rollout graph", async () => {
    const eu = group(1, "eu-shops", { region: "eu" });
    const us = group(2, "us-shops", { region: "us" });
    const history = open(`${applicationsPath}/new/rollout-graph`, {
      draft: draftOfCheckout(4, [ring("all-shops", eu, us)]),
      landscapes: [
        landscape(1, "shop-berlin", { region: "eu" }),
        landscape(2, "shop-paris", { region: "eu" }),
        landscape(3, "shop-ohio", { region: "us" }),
        landscape(4, "shop-texas", { region: "us" }),
      ],
      groups: [eu, us],
    });

    click(await eventually(() => ringButton("all-shops")));
    await eventually(() => ringPanel("all-shops"));
    await pickWithKeyboard("all-shops", "Holds", "Group us-shops");
    await eventually(() =>
      expect(accessibleName(ringButton("all-shops"))).toContain("2 landscapes"),
    );
    click(button("Continue"));

    await eventually(() => {
      const errors = Array.from(document.querySelectorAll('[role="alert"]'));
      expect(errors.map((error) => error.textContent).join(" ")).toContain("us-shops");
    });
    await wait(300);
    expect(history.location.pathname).toBe(`${applicationsPath}/new/rollout-graph`);
  });

  it("offers a ring that would close a cycle as disabled under Deploys after", async () => {
    const groups = ["dev", "staging", "prod", "sandbox"].map((env, index) =>
      group(index + 1, env, { env }),
    );
    open(`${applicationsPath}/new/rollout-graph`, {
      draft: draftOfCheckout(
        4,
        groups.map((held) => ring(held.name, held)),
        [
          { from: "dev", to: "staging" },
          { from: "staging", to: "prod" },
        ],
      ),
      landscapes: groups.map((held, index) =>
        landscape(index + 1, `shop-${held.name}`, held.selector),
      ),
      groups,
    });

    click(await eventually(() => ringButton("dev")));
    click(await eventually(() => select("Deploys after", "dev")));

    await eventually(() => expect(isDisabled(option("staging"))).toBe(true));
    expect(isDisabled(option("prod"))).toBe(true);
    expect(isDisabled(option("sandbox"))).toBe(false);
  });
});

describe("the overview of an application", () => {
  afterEach(close);

  // dev, then staging, then prod. The core lists the rings in another order.
  function checkoutInThreeRings(): Core {
    const [dev, staging, prod] = ["dev", "staging", "prod"].map((env, index) =>
      group(index + 1, `${env}-shops`, { env }),
    );
    return {
      landscapes: [
        landscape(1, "shop-dev-1", { env: "dev" }),
        landscape(2, "shop-dev-2", { env: "dev" }),
        landscape(3, "shop-staging-1", { env: "staging" }),
        landscape(4, "shop-staging-2", { env: "staging" }),
        landscape(5, "shop-staging-3", { env: "staging" }),
        landscape(6, "shop-berlin", { env: "prod" }),
        landscape(7, "shop-paris", { env: "prod" }),
        landscape(8, "shop-ohio", { env: "prod" }),
        landscape(9, "shop-texas", { env: "prod" }),
      ],
      groups: [dev, staging, prod],
      application: {
        name: "checkout-api",
        description: "Card checkout for the EU shops",
        rings: [ring("prod", prod), ring("dev", dev), ring("staging", staging)],
        edges: [
          { from: "staging", to: "prod" },
          { from: "dev", to: "staging" },
        ],
        version: 1,
      },
    };
  }

  const checkoutPath = `${applicationsPath}/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0c1`;

  it("shows each ring of a new application as never used, with the ring it deploys after", async () => {
    open(checkoutPath, checkoutInThreeRings());

    await eventually(() => {
      const read = Array.from(document.querySelectorAll("[aria-label], [aria-labelledby], li")).map(
        accessibleName,
      );
      expect(read).toEqual(
        expect.arrayContaining([
          "dev, 2 landscapes, never used, deploys first",
          "staging, 3 landscapes, never used, deploys after dev",
          "prod, 4 landscapes, never used, deploys after staging",
        ]),
      );
    });
  });

  it("carries the new name in the address and on the overview after a Developer renames an application", async () => {
    const core = checkoutInThreeRings();
    const history = open(`${checkoutPath}/settings/general`, core);

    await eventually(() => expect(field("Name").value).toBe("checkout-api"));
    type(field("Name"), "payment-gateway");
    click(button("Save"));

    const renamedPath = `${applicationsPath}/payment-gateway-01kcp5w0g0e8r9v2m4t6x8z0c1`;
    await eventually(() =>
      expect(history.location.pathname).toBe(`${renamedPath}/settings/general`),
    );
    expect(core.application?.name).toBe("payment-gateway");

    click(await eventually(() => link("payment-gateway")));

    await eventually(() => expect(history.location.pathname).toBe(renamedPath));
    await eventually(() => expect(mainHeading()).toBe("payment-gateway"));
  });
});
