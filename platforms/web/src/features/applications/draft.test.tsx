import type { JsonObject, MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import {
  ApplicationService,
  SourceKind,
  SourceRole,
  type ApplicationSchema,
} from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import {
  ConnectionMode,
  DeployMode,
  EnrolmentState,
  LandscapeService,
} from "kden-api/konfidence/landscape/v1alpha1/landscape_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import {
  CredentialKind,
  RepositoryService,
} from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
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

const northwind = { id: "org_01kcp5w0g0e8r9v2m4t6x8z0a1", name: "Northwind", slug: "northwind" };
const payments = {
  id: "prj_01kcp5w0g0e8r9v2m4t6x8z0p1",
  organisationId: northwind.id,
  name: "Payments",
  description: "Payments of the shops",
  etag: "1",
};
const applicationsPath = "/northwind/projects/payments-01kcp5w0g0e8r9v2m4t6x8z0p1/applications";

const githubApp = {
  id: "crd_01kcp5w0g0e8r9v2m4t6x8z0c1",
  projectId: payments.id,
  name: "northwind-github",
  kind: CredentialKind.GITHUB_APP,
  githubAppId: 4711n,
  githubInstallationId: 815n,
  etag: "1",
};
const checkoutRepository = {
  id: "rep_01kcp5w0g0e8r9v2m4t6x8z0r1",
  projectId: payments.id,
  url: "github.com/northwind/checkout-api",
  credentialId: githubApp.id,
  etag: "1",
};
const devGroupId = "lsg_01kcp5w0g0e8r9v2m4t6x8z0g1";
const stagingGroupId = "lsg_01kcp5w0g0e8r9v2m4t6x8z0g2";

// The permissions of the built-in roles on a project (access spec §6).
const viewer = ["project.read", "application.read", "landscape.read"];
const developer = [
  ...viewer,
  "application.edit",
  "values.edit",
  "release.create",
  "promotion.start",
  "promotion.pause",
  "promotion.cancel",
];

type StoredDraft = { step: number; body: JsonObject };
type StoredApplication = MessageInitShape<typeof ApplicationSchema> & { id: string; name: string };

// The body of a draft has the shape of web spec §9l.1. Nothing connects its two rings.
function checkoutDraft(step: number): StoredDraft {
  return {
    step,
    body: {
      version: 1,
      application: { name: "checkout-api", description: "Card checkout for the EU shops" },
      sources: [
        {
          role: "CHART",
          url: checkoutRepository.url,
          repositoryId: checkoutRepository.id,
          credentialId: githubApp.id,
          ref: { kind: "BRANCH", value: "main" },
          paths: ["deploy/chart"],
        },
      ],
      landscapes: { groupIds: [], landscapeIds: [] },
      graph: {
        rings: [
          { name: "dev", groupIds: [devGroupId], landscapeIds: [] },
          { name: "staging", groupIds: [stagingGroupId], landscapeIds: [] },
        ],
        edges: [],
      },
    },
  };
}

function storedApplication(name: string, id: string): StoredApplication {
  return {
    id,
    projectId: payments.id,
    name,
    description: `Runs ${name}`,
    sources: [
      {
        role: SourceRole.CHART,
        kind: SourceKind.GIT,
        repositoryId: checkoutRepository.id,
        ref: { case: "branch", value: "main" },
        paths: ["deploy/chart"],
      },
    ],
    graph: { rings: [{ name: "dev", landscapeGroupIds: [devGroupId] }] },
    createTime: timestampFromDate(new Date("2026-12-01T10:00:00Z")),
    etag: "1",
  };
}

const ledgerSync = () => storedApplication("ledger-sync", "app_01kcp5w0g0e8r9v2m4t6x8z0b1");

type Installation = {
  transport: Transport;
  applications: StoredApplication[];
  draft: StoredDraft | undefined;
  // The saves of the draft that the core received and has not answered.
  runningSaves: number;
  holdSaves: () => void;
  finishSaves: () => void;
  // The core writes the next application, and its answer never arrives.
  loseNextCreateAnswer: boolean;
};

function installation(options: {
  permissions: string[];
  draft?: StoredDraft;
  applications?: StoredApplication[];
  repositories?: (typeof checkoutRepository)[];
}): Installation {
  const repositories = [...(options.repositories ?? [checkoutRepository])];
  const creates = new Map<string, { input: string; application: StoredApplication }>();
  let savesMayFinish = Promise.resolve();
  let finishSaves = () => {};

  const mayEdit = () => {
    if (!options.permissions.includes("application.edit")) {
      throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
    }
  };
  const landscape = (id: string, name: string, stage: string) => ({
    id,
    organisationId: northwind.id,
    name,
    labels: { stage },
    deployMode: DeployMode.OPEN_DEPLOY,
    connectionMode: ConnectionMode.ONLINE,
    enrolmentState: EnrolmentState.ENROLLED,
    etag: "1",
  });

  const state: Installation = {
    applications: [...(options.applications ?? [])],
    draft: options.draft,
    runningSaves: 0,
    holdSaves: () => {
      savesMayFinish = new Promise<void>((resolve) => {
        finishSaves = resolve;
      });
    },
    finishSaves: () => finishSaves(),
    loseNextCreateAnswer: false,
    transport: createRouterTransport(({ service }) => {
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
            email: "ada@northwind.example",
            expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
          },
        }),
      });
      service(MemberService, { listMyOrganisations: () => ({ organisations: [northwind] }) });
      service(RoleService, {
        getMyAccess: (request) => ({
          permissions: request.projectId === "" ? [] : options.permissions,
        }),
      });
      service(ProjectService, {
        listProjects: () => ({ projects: [payments], totalSize: 1 }),
        getProject: () => ({ project: payments }),
        getLandingProject: () => ({ project: payments }),
        markProjectVisited: () => ({}),
      });
      service(LandscapeService, {
        listLandscapes: () => ({
          landscapes: [
            landscape("lsc_01kcp5w0g0e8r9v2m4t6x8z0d1", "eu-dev-1", "dev"),
            landscape("lsc_01kcp5w0g0e8r9v2m4t6x8z0d2", "eu-staging-1", "staging"),
          ],
          totalSize: 2,
        }),
        listLandscapeGroups: () => ({
          landscapeGroups: [
            {
              id: devGroupId,
              organisationId: northwind.id,
              name: "dev",
              selector: { stage: "dev" },
              enrolledMemberCount: 1,
              etag: "1",
            },
            {
              id: stagingGroupId,
              organisationId: northwind.id,
              name: "staging",
              selector: { stage: "staging" },
              enrolledMemberCount: 1,
              etag: "1",
            },
          ],
          totalSize: 2,
        }),
      });
      service(RepositoryService, {
        listRepositories: () => ({ repositories, totalSize: repositories.length }),
        listCredentials: () => ({ credentials: [githubApp], totalSize: 1 }),
        createRepository: (request) => {
          mayEdit();
          const url = (request.repository?.url ?? "").replace("https://", "");
          const known = repositories.find((repository) => repository.url === url);
          if (known) return { repository: known };
          const created = {
            ...checkoutRepository,
            url,
            credentialId: request.repository?.credentialId ?? "",
          };
          repositories.push(created);
          return { repository: created };
        },
      });
      service(ApplicationService, {
        listApplications: () => ({
          applications: state.applications,
          totalSize: state.applications.length,
          draft: state.draft,
        }),
        getApplication: (request) => {
          const found = state.applications.find(({ id }) => id === request.applicationId);
          if (!found) throw apiError(Code.NotFound, "NOT_FOUND");
          return { application: found };
        },
        getDraft: () => {
          mayEdit();
          return { draft: state.draft };
        },
        saveDraft: async (request) => {
          mayEdit();
          state.runningSaves += 1;
          await savesMayFinish;
          state.runningSaves -= 1;
          state.draft = { step: request.draft?.step ?? 0, body: request.draft?.body ?? {} };
          return { draft: { ...state.draft, updateTime: timestampFromDate(new Date()) } };
        },
        discardDraft: () => {
          mayEdit();
          state.draft = undefined;
          return {};
        },
        // One transaction writes the application and deletes the draft (application spec §3).
        createApplication: (request) => {
          mayEdit();
          const name = request.application?.name ?? "";
          const input = JSON.stringify(request.application);
          const earlier = creates.get(request.requestId);
          if (earlier) {
            if (earlier.input !== input) {
              throw apiError(Code.FailedPrecondition, "REQUEST_ID_REUSED");
            }
            return { application: earlier.application };
          }
          if (state.applications.some((application) => application.name === name)) {
            throw apiError(Code.AlreadyExists, "APPLICATION_NAME_TAKEN");
          }
          const application: StoredApplication = {
            id: "app_01kcp5w0g0e8r9v2m4t6x8z0k7",
            projectId: payments.id,
            name,
            description: request.application?.description,
            sources: request.application?.sources,
            graph: request.application?.graph,
            createTime: timestampFromDate(new Date()),
            etag: "1",
          };
          creates.set(request.requestId, { input, application });
          state.applications.push(application);
          state.draft = undefined;
          if (state.loseNextCreateAnswer) {
            state.loseNextCreateAnswer = false;
            throw new ConnectError("connection lost", Code.Unavailable);
          }
          return { application };
        },
      });
    }),
  };
  return state;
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

// Returns what `find` returns, once it stops throwing.
async function eventually<T>(find: () => T, timeoutMs = 3000): Promise<T> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    try {
      return find();
    } catch (err) {
      if (Date.now() > deadline) throw err;
    }
    await wait(10);
  }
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

function findAll(selector: string, within: ParentNode = document): HTMLElement[] {
  return Array.from(within.querySelectorAll<HTMLElement>(selector));
}

const actionSelector = 'button, a, [role="button"], [role="link"]';

// An action is a button or a link, because a person presses both alike.
function findAction(name: string | RegExp, within?: ParentNode): HTMLElement | undefined {
  return findAll(actionSelector, within).find((candidate) =>
    typeof name === "string"
      ? accessibleName(candidate) === name
      : name.test(accessibleName(candidate)),
  );
}

async function press(name: string | RegExp, within?: ParentNode): Promise<void> {
  const target = await eventually(() => {
    const found = findAction(name, within);
    if (!found) throw new Error(`no button or link named ${name}`);
    return found;
  });
  act(() => target.click());
}

type TextInput = HTMLInputElement | HTMLTextAreaElement;

function findField(name: string): TextInput | undefined {
  return findAll('input:not([type="radio"], [type="checkbox"]), textarea').find(
    (input) => accessibleName(input) === name,
  ) as TextInput | undefined;
}

function field(name: string): TextInput {
  const found = findField(name);
  if (!found) throw new Error(`no field named ${name}`);
  return found;
}

// React tracks the value of a field itself, so the value goes through the native setter
// before the input event, as a browser does when a person types.
async function type(name: string, value: string): Promise<void> {
  const input = await eventually(() => field(name));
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

function choice(kind: "radio" | "checkbox", name: string): HTMLInputElement {
  const found = findAll(`input[type="${kind}"]`).find((input) => accessibleName(input) === name);
  if (!found) throw new Error(`no ${kind} named ${name}`);
  return found as HTMLInputElement;
}

async function pick(kind: "radio" | "checkbox", name: string): Promise<void> {
  const input = await eventually(() => choice(kind, name));
  act(() => input.click());
}

async function pickCredential(name: string): Promise<void> {
  await press(/Credential/);
  const option = await eventually(() => {
    const found = findAll('[role="option"]').find((candidate) =>
      (candidate.textContent ?? "").includes(name),
    );
    if (!found) throw new Error(`no credential ${name}`);
    return found;
  });
  act(() => option.click());
}

async function confirmDiscard(): Promise<void> {
  const dialog = await eventually(() => {
    const found = findAll('[role="dialog"], [role="alertdialog"]').find((candidate) =>
      (candidate.textContent ?? "").includes("Discard draft?"),
    );
    if (!found) throw new Error("no dialog Discard draft?");
    return found;
  });
  await press("Discard draft", dialog);
}

async function expectPath(history: RouterHistory, path: string): Promise<void> {
  await eventually(() => expect(history.location.pathname).toBe(path));
}

async function expectEarlierInput(history: RouterHistory): Promise<void> {
  await press("Back");
  await expectPath(history, `${applicationsPath}/new/sources`);
  await eventually(() =>
    expect(field("Repository").value).toBe("github.com/northwind/checkout-api"),
  );
  await eventually(() => expect(findAction(/northwind-github · GitHub App/)).toBeDefined());
  expect(choice("radio", "Branch").checked).toBe(true);
  expect(field("Branch").value).toBe("main");
  expect(field("Chart path").value).toBe("deploy/chart");

  await press("Back");
  await expectPath(history, `${applicationsPath}/new/application`);
  await eventually(() => expect(field("Name").value).toBe("checkout-api"));
  expect(field("Description (optional)").value).toBe("Card checkout for the EU shops");
}

const draftMark = "only you see it";
const overviewPath = `${applicationsPath}/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0k7`;

describe("the draft of a new application", () => {
  afterEach(close);

  it("lets a Developer who left the wizard in step 3 continue there from the Applications page, with every input of the earlier steps", async () => {
    const core = installation({ permissions: developer, repositories: [] });
    const firstVisit = open(applicationsPath, core.transport);

    await press("Add an application");
    await type("Name", "checkout-api");
    await type("Description (optional)", "Card checkout for the EU shops");
    await press("Continue");
    await expectPath(firstVisit, `${applicationsPath}/new/sources`);
    await type("Repository", "github.com/northwind/checkout-api");
    await pickCredential("northwind-github · GitHub App");
    await pick("radio", "Branch");
    await type("Branch", "main");
    await type("Chart path", "deploy/chart");
    await press("Continue");
    await expectPath(firstVisit, `${applicationsPath}/new/landscapes`);
    await pick("checkbox", "dev");
    await press("Applications");
    await expectPath(firstVisit, applicationsPath);
    await eventually(() => expect(pageText()).toContain(`Draft · step 3 of 5 · ${draftMark}`));

    // A new visit starts without the memory of the first one.
    close();
    const secondVisit = open(applicationsPath, core.transport);
    await press("Continue");

    await expectPath(secondVisit, `${applicationsPath}/new/landscapes`);
    await eventually(() => expect(choice("checkbox", "dev").checked).toBe(true));
    await expectEarlierInput(secondVisit);
  }, 20_000);

  it("opens the existing draft for a Developer who adds an application, and loses none of its input", async () => {
    const core = installation({ permissions: developer, draft: checkoutDraft(3) });
    const history = open(applicationsPath, core.transport);

    await eventually(() => expect(pageText()).toContain(draftMark));
    await press("Add an application");

    await expectPath(history, `${applicationsPath}/new/landscapes`);
    await eventually(() => expect(choice("checkbox", "dev").checked).toBe(true));
    expect(choice("checkbox", "staging").checked).toBe(true);
    await expectEarlierInput(history);
    expect(core.draft).toEqual(checkoutDraft(3));
  }, 20_000);

  it("removes the draft from the Applications page once the Developer confirms that they discard it", async () => {
    const core = installation({
      permissions: developer,
      draft: checkoutDraft(3),
      applications: [ledgerSync()],
    });
    open(applicationsPath, core.transport);

    await eventually(() => expect(pageText()).toContain(draftMark));
    await press("Discard");
    await eventually(() => expect(pageText()).toContain("Discard draft?"));
    expect(core.draft).toEqual(checkoutDraft(3));
    await confirmDiscard();

    await eventually(() => expect(pageText()).not.toContain(draftMark));
    expect(pageText()).toContain("ledger-sync");
    expect(core.draft).toBeUndefined();
  });

  it.each<{ origin: string; body: JsonObject }>([
    { origin: "of another version", body: { ...checkoutDraft(3).body, version: 2 } },
    { origin: "of an unknown shape", body: { version: 1, application: "checkout-api" } },
  ])(
    "says that a draft $origin cannot be opened, and offers only to discard it",
    async ({ body }) => {
      const core = installation({ permissions: developer, draft: { step: 3, body } });
      open(applicationsPath, core.transport);

      await eventually(() => expect(pageText()).toContain(draftMark));
      expect(findAction("Discard")).toBeDefined();
      expect(findAction("Continue")).toBeUndefined();

      close();
      const history = open(`${applicationsPath}/new`, core.transport);
      await eventually(() => expect(pageText()).toContain("This draft cannot be opened"));
      expect(findAction("Continue")).toBeUndefined();
      expect(findAction("Back")).toBeUndefined();
      expect(findField("Name")).toBeUndefined();

      await press("Discard draft");
      await confirmDiscard();
      await expectPath(history, applicationsPath);
      await eventually(() => expect(pageText()).toContain("No applications"));
      expect(core.draft).toBeUndefined();
    },
  );

  it("shows a Viewer the applications, without a button to add one and without a draft", async () => {
    // The draft stems from the time when the person was a Developer.
    const core = installation({
      permissions: viewer,
      draft: checkoutDraft(3),
      applications: [ledgerSync()],
    });
    open(applicationsPath, core.transport);

    await eventually(() => expect(findAction("ledger-sync")).toBeDefined());
    // Every read of the page has answered by now.
    await wait(300);
    expect(findAction("Add an application")).toBeUndefined();
    expect(pageText()).not.toContain(draftMark);
    expect(findAction("Continue")).toBeUndefined();
    expect(findAction("Discard")).toBeUndefined();
  });
});

describe("the review of a new application", () => {
  afterEach(close);

  it("warns a Developer that two rings without an order between them start at the same time, and names both", async () => {
    const core = installation({ permissions: developer, draft: checkoutDraft(5) });
    open(`${applicationsPath}/new/review`, core.transport);

    // The cards of the review name the rings too, so the names must stand in the warning itself.
    await eventually(() => {
      const warning = findAll("body *").find((candidate) => {
        const text = candidate.textContent ?? "";
        return (
          text.includes("2 rings start at the same time") &&
          candidate.querySelector(`h1, ${actionSelector}`) === null &&
          /\bdev\b/.test(text) &&
          /\bstaging\b/.test(text)
        );
      });
      expect(warning).toBeDefined();
    });
  });

  it("leads a Developer who creates an application under a taken name back to the name with the error, and keeps the draft", async () => {
    const taken = storedApplication("checkout-api", "app_01kcp5w0g0e8r9v2m4t6x8z0b2");
    const core = installation({
      permissions: developer,
      draft: checkoutDraft(5),
      applications: [taken],
    });
    const history = open(`${applicationsPath}/new/review`, core.transport);

    await press("Create application");

    await expectPath(history, `${applicationsPath}/new/application`);
    await eventually(() =>
      expect(textOfIds(field("Name").getAttribute("aria-describedby"))).toContain(
        "This name is taken in the project",
      ),
    );
    expect(field("Name").value).toBe("checkout-api");
    expect(core.applications).toEqual([taken]);
    expect(core.draft?.body).toEqual(checkoutDraft(5).body);
  });

  it("creates the application while the draft is still being saved, and the draft does not come back", async () => {
    const core = installation({ permissions: developer, draft: checkoutDraft(5) });
    const history = open(`${applicationsPath}/new/review`, core.transport);

    await press("Edit Application");
    await expectPath(history, `${applicationsPath}/new/application`);
    core.holdSaves();
    await type("Description (optional)", "Card checkout for every shop");
    await press(/\bReview\b/);
    await expectPath(history, `${applicationsPath}/new/review`);
    await eventually(() => expect(core.runningSaves).toBeGreaterThan(0));
    await press("Create application");
    await wait(200);
    core.finishSaves();

    await expectPath(history, overviewPath);
    // A save starts 2 s after the last edit at the latest, so a late one has arrived by then.
    await wait(2500);
    expect(core.applications).toEqual([
      expect.objectContaining({
        name: "checkout-api",
        description: "Card checkout for every shop",
      }),
    ]);
    expect(core.draft).toBeUndefined();

    close();
    open(applicationsPath, core.transport);
    await eventually(() => expect(findAction("checkout-api")).toBeDefined());
    expect(pageText()).not.toContain(draftMark);
  }, 20_000);

  it("makes one application and opens its overview when the first answer was lost and the Developer tries again", async () => {
    const core = installation({ permissions: developer, draft: checkoutDraft(5) });
    core.loseNextCreateAnswer = true;
    const history = open(`${applicationsPath}/new/review`, core.transport);

    await press("Create application");
    await eventually(() =>
      expect(pageText()).toContain("The application was not created. Try again."),
    );
    await press("Create application");

    await expectPath(history, overviewPath);
    await eventually(() => expect(pageText()).toContain("No rollout has reached a ring yet"));
    expect(core.applications).toHaveLength(1);
  });
});
