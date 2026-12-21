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
import { LandscapeService } from "kden-api/konfidence/landscape/v1alpha1/landscape_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import {
  CredentialKind,
  RepositoryService,
} from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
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

const northwind = {
  id: "org_01kcp5w0g0e8r9v2m4t6x8z0a1",
  name: "Northwind Telecom",
  slug: "northwind",
};
const payments = {
  id: "prj_01kcp5w0g0e8r9v2m4t6x8z0p1",
  organisationId: northwind.id,
  name: "Payments",
  description: "Payments of the EU shops",
  etag: "1",
};
const applicationId = "app_01kcp5w0g0e8r9v2m4t6x8z0a7";
const applicationsPath = "/northwind/projects/payments-01kcp5w0g0e8r9v2m4t6x8z0p1/applications";
const sourcesStep = `${applicationsPath}/new/sources`;
const sourcesSettings = `${applicationsPath}/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0a7/settings/sources`;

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

type StoredCredential = {
  id: string;
  name: string;
  kind: CredentialKind;
  githubAppId: bigint;
  githubInstallationId: bigint;
};
type StoredRepository = { id: string; url: string; credentialId: string; version: number };
type StoredApplication = { version: number; repositoryId: string; branch: string };
type StoredDraft = { step: number; body: JsonObject };

const northwindGithub: StoredCredential = {
  id: "crd_01kcp5w0g0e8r9v2m4t6x8z0c1",
  name: "northwind-github",
  kind: CredentialKind.GITHUB_APP,
  githubAppId: 912345n,
  githubInstallationId: 51234567n,
};
const northwindToken: StoredCredential = {
  id: "crd_01kcp5w0g0e8r9v2m4t6x8z0c2",
  name: "northwind-token",
  kind: CredentialKind.PERSONAL_ACCESS_TOKEN,
  githubAppId: 0n,
  githubInstallationId: 0n,
};
const createdCredentialId = "crd_01kcp5w0g0e8r9v2m4t6x8z0c9";

function checkoutRepository(): StoredRepository {
  return {
    id: "rep_01kcp5w0g0e8r9v2m4t6x8z0r1",
    url: "github.com/northwind/checkout-api",
    credentialId: northwindGithub.id,
    version: 1,
  };
}

// A draft that reached step 2, in the shape of web spec §9l.1.
function draftInSources(url: string): StoredDraft {
  return {
    step: 2,
    body: {
      version: 1,
      application: { name: "checkout-api", description: "Card checkout for the EU shops" },
      sources: [
        {
          role: "CHART",
          url,
          repositoryId: "",
          credentialId: "",
          ref: { kind: "BRANCH", value: "main" },
          paths: ["deploy/chart"],
        },
      ],
      landscapes: { groupIds: [], landscapeIds: [] },
      graph: { rings: [], edges: [] },
    },
  };
}

type DraftSourceInit = {
  url: string;
  repositoryId?: string;
  credentialId?: string;
};

function chartSource(init: DraftSourceInit): JsonObject {
  return {
    role: "CHART",
    url: init.url,
    repositoryId: init.repositoryId ?? "",
    credentialId: init.credentialId ?? "",
    ref: { kind: "BRANCH", value: "main" },
    paths: ["deploy/chart"],
  };
}

function valuesSource(init: DraftSourceInit): JsonObject {
  return {
    role: "VALUES",
    url: init.url,
    repositoryId: init.repositoryId ?? "",
    credentialId: init.credentialId ?? "",
    ref: { kind: "BRANCH", value: "main" },
    paths: ["values/prod.yaml"],
  };
}

// A draft that reached step 2 with the given sources.
function draftWithSources(sources: JsonObject[]): StoredDraft {
  const draft = draftInSources("");
  return { ...draft, body: { ...draft.body, sources } };
}

// What the core stores about the project Payments. `savedDrafts` keeps every draft it ever received.
// The core is unavailable once for each create of a repository with a URL of `failingCreates`.
type Stored = {
  credentials: StoredCredential[];
  repositories: StoredRepository[];
  application?: StoredApplication;
  draft?: StoredDraft;
  savedDrafts: StoredDraft[];
  failingCreates?: string[];
};

function storedWith(stored: Partial<Stored>): Stored {
  return { credentials: [], repositories: [], savedDrafts: [], ...stored };
}

// The stored form of a repository URL (repository spec §2).
function canonicalUrl(url: string): string {
  const match = /^(?:https:\/\/github\.com\/|git@github\.com:)([^/]+)\/([^/]+?)(?:\.git)?$/.exec(
    url,
  );
  if (!match) throw apiError(Code.InvalidArgument, "INVALID_REQUEST");
  return `github.com/${match[1]}/${match[2]}`.toLowerCase();
}

// The API as a Developer of the project Payments sees it.
function installation(stored: Stored): Transport {
  const repositoryMessage = (repository: StoredRepository) => ({
    id: repository.id,
    projectId: payments.id,
    url: repository.url,
    credentialId: repository.credentialId,
    etag: String(repository.version),
  });
  const credentialMessage = (credential: StoredCredential) => ({
    ...credential,
    projectId: payments.id,
    etag: "1",
  });
  const applicationMessage = (application: StoredApplication) => ({
    id: applicationId,
    projectId: payments.id,
    name: "checkout-api",
    description: "Card checkout for the EU shops",
    sources: [
      {
        role: SourceRole.CHART,
        kind: SourceKind.GIT,
        repositoryId: application.repositoryId,
        ref: { case: "branch" as const, value: application.branch },
        paths: ["deploy/chart"],
      },
    ],
    graph: {
      rings: [{ name: "dev", landscapeGroupIds: ["lsg_01kcp5w0g0e8r9v2m4t6x8z0g1"] }],
      edges: [],
    },
    createTime: timestampFromDate(new Date("2026-12-18T09:00:00Z")),
    etag: String(application.version),
  });
  const draftMessage = () =>
    stored.draft && { ...stored.draft, updateTime: timestampFromDate(new Date()) };

  return createRouterTransport(({ service }) => {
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
    service(MemberService, {
      listMyOrganisations: () => ({ organisations: [northwind] }),
    });
    service(RoleService, {
      getMyAccess: (request) => ({
        permissions: request.projectId === "" ? [] : developer,
        canInvite: false,
      }),
    });
    service(ProjectService, {
      listProjects: () => ({ projects: [payments], totalSize: 1 }),
      getProject: () => ({ project: payments }),
      getLandingProject: () => ({ project: payments }),
      markProjectVisited: () => ({}),
    });
    service(LandscapeService, {
      listLandscapes: () => ({}),
      listLandscapeGroups: () => ({}),
    });
    service(RepositoryService, {
      listRepositories: () => ({
        repositories: stored.repositories.map(repositoryMessage),
        totalSize: stored.repositories.length,
      }),
      createRepository: (request) => {
        const url = canonicalUrl(request.repository?.url ?? "");
        if (stored.failingCreates?.includes(url)) {
          stored.failingCreates = stored.failingCreates.filter((failing) => failing !== url);
          throw apiError(Code.Unavailable, "UNAVAILABLE");
        }
        let repository = stored.repositories.find((known) => known.url === url);
        if (!repository) {
          repository = {
            id: `rep_01kcp5w0g0e8r9v2m4t6x8z0s${stored.repositories.length}`,
            url,
            credentialId: request.repository?.credentialId ?? "",
            version: 1,
          };
          stored.repositories.push(repository);
        }
        return { repository: repositoryMessage(repository) };
      },
      updateRepository: (request) => {
        const repository = stored.repositories.find((known) => known.id === request.repository?.id);
        if (!repository) throw apiError(Code.NotFound, "NOT_FOUND");
        if (request.repository?.etag !== String(repository.version)) {
          throw apiError(Code.Aborted, "STALE_ETAG");
        }
        repository.credentialId = request.repository.credentialId;
        repository.version += 1;
        return { repository: repositoryMessage(repository) };
      },
      listCredentials: () => ({
        credentials: stored.credentials.map(credentialMessage),
        totalSize: stored.credentials.length,
      }),
      createCredential: (request) => {
        const { credential } = request;
        if (!credential || request.secret === "") {
          throw apiError(Code.InvalidArgument, "INVALID_REQUEST");
        }
        if (stored.credentials.some((known) => known.name === credential.name)) {
          throw apiError(Code.AlreadyExists, "CREDENTIAL_NAME_TAKEN");
        }
        const created: StoredCredential = {
          id: createdCredentialId,
          name: credential.name,
          kind: credential.kind,
          githubAppId: credential.githubAppId,
          githubInstallationId: credential.githubInstallationId,
        };
        stored.credentials.push(created);
        return { credential: credentialMessage(created) };
      },
    });
    service(ApplicationService, {
      listApplications: () => ({
        applications: stored.application ? [applicationMessage(stored.application)] : [],
        totalSize: stored.application ? 1 : 0,
        draft: draftMessage(),
      }),
      getApplication: (request) => {
        if (!stored.application || request.applicationId !== applicationId) {
          throw apiError(Code.NotFound, "NOT_FOUND");
        }
        return { application: applicationMessage(stored.application) };
      },
      replaceSources: (request) => {
        if (!stored.application) throw apiError(Code.NotFound, "NOT_FOUND");
        if (request.etag !== String(stored.application.version)) {
          throw apiError(Code.Aborted, "STALE_ETAG");
        }
        const [chart] = request.sources;
        stored.application = {
          version: stored.application.version + 1,
          repositoryId: chart?.repositoryId ?? "",
          branch: chart?.ref.case === "branch" ? chart.ref.value : "",
        };
        return { application: applicationMessage(stored.application) };
      },
      getDraft: () => ({ draft: draftMessage() }),
      saveDraft: (request) => {
        stored.draft = { step: request.draft?.step ?? 1, body: request.draft?.body ?? {} };
        stored.savedDrafts.push(stored.draft);
        return { draft: draftMessage() };
      },
      discardDraft: () => {
        stored.draft = undefined;
        return {};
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

async function eventually(check: () => unknown, timeoutMs = 3000): Promise<void> {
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
  if (element instanceof HTMLFieldSetElement) {
    return (element.querySelector("legend")?.textContent ?? "").trim();
  }
  const labels = (element as HTMLInputElement).labels;
  if (labels && labels.length > 0) return (labels[0].textContent ?? "").trim();
  return (element.textContent ?? "").trim();
}

function named(selector: string, name: string, within: ParentNode): HTMLElement | undefined {
  return Array.from(within.querySelectorAll<HTMLElement>(selector)).find(
    (candidate) => accessibleName(candidate) === name,
  );
}

type Field = HTMLInputElement | HTMLTextAreaElement;

// The chart source stands first on the page, so a field without a group is the one of the chart.
function field(name: string, within: ParentNode = document): Field {
  const found = named('input:not([type="radio"]), textarea', name, within);
  if (!found) throw new Error(`no field named ${name}`);
  return found as Field;
}

function errorAt(input: Field): string {
  return input.getAttribute("aria-invalid") === "true"
    ? textOfIds(input.getAttribute("aria-describedby"))
    : "";
}

function findGroup(name: string): HTMLElement | undefined {
  return named('[role="group"], fieldset', name, document);
}

function group(name: string): HTMLElement {
  const found = findGroup(name);
  if (!found) throw new Error(`no group named ${name}`);
  return found;
}

function press(name: string, within: ParentNode = document): void {
  const found = named("button, a[href]", name, within);
  if (!found) throw new Error(`no button or link named ${name}`);
  act(() => found.click());
}

// React tracks the value of a field itself, so the value goes through the native setter
// before the input event, as a browser does when a person types.
function type(input: Field, value: string): void {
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

// A card of a choice may hold a description after its name.
function radio(groupName: string, name: string, within: ParentNode = document): HTMLInputElement {
  const choices = named('[role="radiogroup"]', groupName, within);
  const found = Array.from(
    choices?.querySelectorAll<HTMLInputElement>('input[type="radio"]') ?? [],
  ).find((choice) => accessibleName(choice).startsWith(name));
  if (!found) throw new Error(`no choice ${name} in ${groupName}`);
  return found;
}

// A select is a button that opens a list. Its name holds the chosen value and the label.
// The chart source stands first on the page, so a select without a group is the one of the chart.
function credentialSelect(within: ParentNode = document): HTMLElement {
  const found = Array.from(
    within.querySelectorAll<HTMLElement>('button[aria-haspopup="listbox"]'),
  ).find((button) => /\bCredential$/.test(accessibleName(button)));
  if (!found) throw new Error("no select named Credential");
  return found;
}

function chosenCredential(within: ParentNode = document): string {
  return credentialSelect(within).textContent ?? "";
}

async function chooseCredential(name: string, within: ParentNode = document): Promise<void> {
  act(() => credentialSelect(within).click());
  await eventually(() => expect(named('[role="option"]', name, document)).toBeDefined());
  act(() => named('[role="option"]', name, document)?.click());
}

afterEach(() => {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
});

describe("the credential of a new application", () => {
  it("is chosen as soon as a Developer created it, and the draft they leave behind holds no secret", async () => {
    const token = "github_pat_11NORTHWIND0checkout";
    const stored = storedWith({ draft: draftInSources("github.com/northwind/checkout-api") });
    open(sourcesStep, installation(stored));
    await eventually(() => expect(chosenCredential()).toContain("Public repository"));

    await chooseCredential("New credential");
    await eventually(() => group("New credential"));
    act(() =>
      radio("Kind of credential", "Personal Access Token", group("New credential")).click(),
    );
    await eventually(() => field("Token", group("New credential")));
    type(field("Name", group("New credential")), "northwind-token");
    type(field("Token", group("New credential")), token);
    press("Create credential", group("New credential"));

    await eventually(() =>
      expect(chosenCredential()).toContain("northwind-token · Personal Access Token"),
    );
    expect(findGroup("New credential")).toBeUndefined();

    press("Applications");
    await eventually(() => expect(pageText()).toContain("only you see it"));
    await eventually(() =>
      expect(stored.draft?.body.sources).toEqual([
        expect.objectContaining({ credentialId: createdCredentialId }),
      ]),
    );
    expect(JSON.stringify(stored.savedDrafts)).not.toContain(token);
  });

  it("is named in the saved draft at once, without waiting for the edit timer", async () => {
    const stored = storedWith({ draft: draftInSources("github.com/northwind/checkout-api") });
    open(sourcesStep, installation(stored));
    await eventually(() => expect(chosenCredential()).toContain("Public repository"));

    await chooseCredential("New credential");
    await eventually(() => group("New credential"));
    act(() =>
      radio("Kind of credential", "Personal Access Token", group("New credential")).click(),
    );
    await eventually(() => field("Token", group("New credential")));
    type(field("Name", group("New credential")), "northwind-token");
    type(field("Token", group("New credential")), "github_pat_11NORTHWIND0checkout");
    press("Create credential", group("New credential"));
    await eventually(() =>
      expect(chosenCredential()).toContain("northwind-token · Personal Access Token"),
    );

    // The draft saves 2 s after an edit, so a save within 1 s comes from the create.
    await eventually(
      () =>
        expect(stored.draft?.body.sources).toEqual([
          expect.objectContaining({ credentialId: createdCredentialId }),
        ]),
      1000,
    );
  });

  it("never reaches the draft when a Developer pastes a repository URL that holds a login", async () => {
    const token = "ghp_northwind0checkout0secret";
    const stored = storedWith({ draft: draftInSources("") });
    open(sourcesStep, installation(stored));
    await eventually(() => credentialSelect());

    type(field("Repository"), `https://${token}@github.com/northwind/checkout-api`);
    press("Applications");

    await eventually(() => expect(pageText()).toContain("only you see it"));
    await eventually(() => expect(stored.savedDrafts.length).toBeGreaterThan(0));
    expect(JSON.stringify(stored.savedDrafts)).toContain("github.com/northwind/checkout-api");
    expect(JSON.stringify(stored.savedDrafts)).not.toContain(token);
  });

  it("shows a taken name at the name, and keeps every input of the Developer", async () => {
    const privateKey = "-----BEGIN RSA PRIVATE KEY-----\nnorthwind\n-----END RSA PRIVATE KEY-----";
    const stored = storedWith({
      credentials: [northwindGithub],
      draft: draftInSources("github.com/northwind/checkout-api"),
    });
    open(sourcesStep, installation(stored));
    await eventually(() => credentialSelect());

    await chooseCredential("New credential");
    await eventually(() => group("New credential"));
    act(() => radio("Kind of credential", "GitHub App", group("New credential")).click());
    await eventually(() => field("Private key", group("New credential")));
    type(field("Name", group("New credential")), "northwind-github");
    type(field("App ID", group("New credential")), "700100");
    type(field("Installation ID", group("New credential")), "48000200");
    type(field("Private key", group("New credential")), privateKey);
    press("Create credential", group("New credential"));

    await eventually(() =>
      expect(errorAt(field("Name", group("New credential")))).toContain("This name is taken"),
    );
    const form = group("New credential");
    expect(radio("Kind of credential", "GitHub App", form).checked).toBe(true);
    expect(field("Name", form).value).toBe("northwind-github");
    expect(field("App ID", form).value).toBe("700100");
    expect(field("Installation ID", form).value).toBe("48000200");
    expect(field("Private key", form).value).toBe(privateKey);
    expect(field("Repository").value).toBe("github.com/northwind/checkout-api");
    expect(field("Branch").value).toBe("main");
    expect(field("Chart path").value).toBe("deploy/chart");
  });
});

describe("a repository that the project already knows", () => {
  it("shows its stored credential once a Developer typed its URL, and warns that another choice affects other applications", async () => {
    const warning = "This changes the credential for every application that reads this repository.";
    const stored = storedWith({
      credentials: [northwindGithub, northwindToken],
      repositories: [checkoutRepository()],
      draft: draftInSources(""),
    });
    open(sourcesStep, installation(stored));
    await eventually(() => expect(chosenCredential()).toContain("Public repository"));

    type(field("Repository"), "https://github.com/northwind/checkout-api.git");

    await eventually(() => expect(chosenCredential()).toContain("northwind-github · GitHub App"));
    expect(pageText()).not.toContain(warning);

    await chooseCredential("northwind-token · Personal Access Token");

    await eventually(() => expect(pageText()).toContain(warning));
    expect(chosenCredential()).toContain("northwind-token · Personal Access Token");

    press("Continue");

    await eventually(() =>
      expect(stored.repositories).toEqual([
        expect.objectContaining({
          url: "github.com/northwind/checkout-api",
          credentialId: northwindToken.id,
        }),
      ]),
    );
  });

  it("gives back the Developer's own choice once a URL typed key by key no longer names the known repository", async () => {
    const checkout: StoredRepository = {
      id: "rep_01kcp5w0g0e8r9v2m4t6x8z0r2",
      url: "github.com/northwind/checkout",
      credentialId: northwindToken.id,
      version: 1,
    };
    const stored = storedWith({
      credentials: [northwindGithub, northwindToken],
      repositories: [checkout],
      draft: draftInSources(""),
    });
    const history = open(sourcesStep, installation(stored));
    await eventually(() => expect(chosenCredential()).toContain("Public repository"));

    await chooseCredential("northwind-github · GitHub App");
    const url = "github.com/northwind/checkout-api";
    for (let length = 1; length <= url.length; length++) {
      type(field("Repository"), url.slice(0, length));
    }

    expect(chosenCredential()).toContain("northwind-github · GitHub App");

    press("Continue");

    await eventually(() =>
      expect(history.location.pathname).toBe(`${applicationsPath}/new/landscapes`),
    );
    expect(stored.repositories).toEqual([
      { ...checkout },
      expect.objectContaining({
        url: "github.com/northwind/checkout-api",
        credentialId: northwindGithub.id,
      }),
    ]);
  });

  it("gives the new choice of a Developer to both sources that read it, and Continue stores it once", async () => {
    const repository = checkoutRepository();
    const stored = storedWith({
      credentials: [northwindGithub, northwindToken],
      repositories: [repository],
      draft: draftWithSources([
        chartSource({
          url: repository.url,
          repositoryId: repository.id,
          credentialId: northwindGithub.id,
        }),
        valuesSource({
          url: repository.url,
          repositoryId: repository.id,
          credentialId: northwindGithub.id,
        }),
      ]),
    });
    const history = open(sourcesStep, installation(stored));
    await eventually(() => expect(chosenCredential()).toContain("northwind-github · GitHub App"));

    await chooseCredential("northwind-token · Personal Access Token");
    press("Edit");
    await eventually(() => group("Values source 1"));

    expect(chosenCredential(group("Values source 1"))).toContain(
      "northwind-token · Personal Access Token",
    );

    press("Done", group("Values source 1"));
    press("Continue");

    await eventually(() =>
      expect(history.location.pathname).toBe(`${applicationsPath}/new/landscapes`),
    );
    expect(stored.repositories).toEqual([
      { ...repository, credentialId: northwindToken.id, version: 2 },
    ]);
  });

  it("is created with the credential a Developer chose at the chart, when a values source reads the same new repository", async () => {
    const url = "github.com/northwind/checkout-api";
    const stored = storedWith({
      credentials: [northwindGithub, northwindToken],
      draft: draftWithSources([chartSource({ url }), valuesSource({ url })]),
    });
    const history = open(sourcesStep, installation(stored));
    await eventually(() => expect(chosenCredential()).toContain("Public repository"));

    await chooseCredential("northwind-token · Personal Access Token");
    press("Continue");

    await eventually(() =>
      expect(history.location.pathname).toBe(`${applicationsPath}/new/landscapes`),
    );
    expect(stored.repositories).toEqual([
      expect.objectContaining({ url, credentialId: northwindToken.id }),
    ]);
  });

  it("shows the credential stored since a draft was saved, and Continue leaves the repository as it is", async () => {
    const repository = { ...checkoutRepository(), credentialId: northwindToken.id };
    const stored = storedWith({
      credentials: [northwindGithub, northwindToken],
      repositories: [repository],
      draft: draftWithSources([
        chartSource({
          url: repository.url,
          repositoryId: repository.id,
          credentialId: northwindGithub.id,
        }),
        valuesSource({
          url: repository.url,
          repositoryId: repository.id,
          credentialId: northwindGithub.id,
        }),
      ]),
    });
    const history = open(sourcesStep, installation(stored));
    await eventually(() => credentialSelect());

    await eventually(() =>
      expect(chosenCredential()).toContain("northwind-token · Personal Access Token"),
    );

    press("Continue");

    await eventually(() =>
      expect(history.location.pathname).toBe(`${applicationsPath}/new/landscapes`),
    );
    expect(stored.repositories).toEqual([repository]);
  });

  it("keeps the change of a Developer after a failed Continue, so the next try shows no change by someone else", async () => {
    const repository = checkoutRepository();
    const stored = storedWith({
      credentials: [northwindGithub, northwindToken],
      repositories: [repository],
      draft: draftWithSources([
        chartSource({ url: repository.url, credentialId: northwindGithub.id }),
        valuesSource({ url: "github.com/northwind/checkout-values" }),
      ]),
      failingCreates: ["github.com/northwind/checkout-values"],
    });
    const history = open(sourcesStep, installation(stored));
    await eventually(() => expect(chosenCredential()).toContain("northwind-github · GitHub App"));

    await chooseCredential("northwind-token · Personal Access Token");
    press("Continue");
    await eventually(() => expect(pageText()).toContain("The repositories were not saved."));
    press("Continue");

    const landscapesStep = `${applicationsPath}/new/landscapes`;
    await eventually(() =>
      expect(
        pageText().includes("Changed by someone else") ||
          history.location.pathname === landscapesStep,
      ).toBe(true),
    );
    expect(pageText()).not.toContain("Changed by someone else");
    expect(history.location.pathname).toBe(landscapesStep);
    expect(stored.repositories).toEqual([
      { ...repository, credentialId: northwindToken.id, version: 2 },
      expect.objectContaining({ url: "github.com/northwind/checkout-values", credentialId: "" }),
    ]);
  });

  it("is named in the draft as soon as Continue created it, even when a later repository failed", async () => {
    const stored = storedWith({
      credentials: [northwindGithub],
      draft: draftWithSources([
        chartSource({ url: "github.com/northwind/checkout-api", credentialId: northwindGithub.id }),
        valuesSource({ url: "github.com/northwind/checkout-values" }),
      ]),
      failingCreates: ["github.com/northwind/checkout-values"],
    });
    open(sourcesStep, installation(stored));
    await eventually(() => expect(chosenCredential()).toContain("northwind-github · GitHub App"));

    press("Continue");
    await eventually(() => expect(pageText()).toContain("The repositories were not saved."));
    const created = stored.repositories.find(
      (repository) => repository.url === "github.com/northwind/checkout-api",
    );
    expect(created).toBeDefined();

    // The edit timer of 2 s must not be what saves it (web spec §9l.1).
    await eventually(
      () =>
        expect(stored.draft?.body.sources).toEqual([
          expect.objectContaining({
            url: "github.com/northwind/checkout-api",
            repositoryId: created?.id,
          }),
          expect.objectContaining({
            url: "github.com/northwind/checkout-values",
            repositoryId: "",
          }),
        ]),
      1000,
    );
  });
});

describe("the chart source", () => {
  it("drops the error at the chart path once a Developer types one", async () => {
    const stored = storedWith({
      draft: draftWithSources([
        { ...chartSource({ url: "github.com/northwind/checkout-api" }), paths: [] },
      ]),
    });
    open(sourcesStep, installation(stored));
    await eventually(() => credentialSelect());

    press("Continue");
    await eventually(() => expect(errorAt(field("Chart path"))).not.toBe(""));

    type(field("Chart path"), "deploy/chart");

    expect(errorAt(field("Chart path"))).toBe("");
  });
});

describe("a values source", () => {
  it("shows an error at the files when a Developer names README.md, and the step stays open", async () => {
    const stored = storedWith({ draft: draftInSources("github.com/northwind/checkout-api") });
    const history = open(sourcesStep, installation(stored));
    await eventually(() => credentialSelect());

    press("Add values source");
    await eventually(() => group("Values source 1"));
    type(field("Repository", group("Values source 1")), "github.com/northwind/checkout-values");
    act(() => radio("Follows", "Branch", group("Values source 1")).click());
    type(field("Branch", group("Values source 1")), "main");
    type(field("Files", group("Values source 1")), "README.md");
    press("Continue");

    await eventually(() => expect(errorAt(field("Files", group("Values source 1")))).not.toBe(""));
    expect(field("Files", group("Values source 1")).value).toBe("README.md");
    await wait(300);
    expect(history.location.pathname).toBe(sourcesStep);
  });

  it("drops the error at the files once a Developer corrects them, and Done then closes the source", async () => {
    const stored = storedWith({ draft: draftInSources("github.com/northwind/checkout-api") });
    open(sourcesStep, installation(stored));
    await eventually(() => credentialSelect());

    press("Add values source");
    await eventually(() => group("Values source 1"));
    type(field("Repository", group("Values source 1")), "github.com/northwind/checkout-values");
    act(() => radio("Follows", "Branch", group("Values source 1")).click());
    type(field("Branch", group("Values source 1")), "main");
    type(field("Files", group("Values source 1")), "README.md");
    press("Continue");
    await eventually(() => expect(errorAt(field("Files", group("Values source 1")))).not.toBe(""));

    type(field("Files", group("Values source 1")), "values/prod.yaml");

    expect(errorAt(field("Files", group("Values source 1")))).toBe("");
    press("Done", group("Values source 1"));
    expect(findGroup("Values source 1")).toBeUndefined();
    expect(pageText()).toContain("github.com/northwind/checkout-values");
  });
});

describe("the sources of an existing application", () => {
  it("shows a Developer that someone else changed them, and keeps the input without overwriting the other change", async () => {
    const stored = storedWith({
      credentials: [northwindGithub],
      repositories: [checkoutRepository()],
      application: { version: 1, repositoryId: checkoutRepository().id, branch: "main" },
    });
    open(sourcesSettings, installation(stored));
    await eventually(() => expect(field("Branch").value).toBe("main"));

    type(field("Branch"), "release/1.4");
    stored.application = { version: 2, repositoryId: checkoutRepository().id, branch: "stable" };
    press("Save changes");

    await eventually(() => expect(pageText()).toContain("Changed by someone else"));
    expect(field("Branch").value).toBe("release/1.4");
    expect(stored.application.branch).toBe("stable");
  });

  it("keeps Save changes disabled while a form for a new credential is still open", async () => {
    const stored = storedWith({
      credentials: [northwindGithub],
      repositories: [checkoutRepository()],
      application: { version: 1, repositoryId: checkoutRepository().id, branch: "main" },
    });
    open(sourcesSettings, installation(stored));
    await eventually(() => expect(field("Branch").value).toBe("main"));

    await chooseCredential("New credential");
    await eventually(() => group("New credential"));
    press("Add values source");
    await eventually(() => group("Values source 1"));
    await chooseCredential("New credential", group("Values source 1"));
    const valuesForm = () => {
      const found = named('[role="group"], fieldset', "New credential", group("Values source 1"));
      if (!found) throw new Error("no form New credential in Values source 1");
      return found;
    };
    await eventually(valuesForm);
    press("Cancel", valuesForm());
    await eventually(() =>
      expect(
        named('[role="group"], fieldset', "New credential", group("Values source 1")),
      ).toBeUndefined(),
    );
    type(field("Branch"), "release/1.4");

    expect(group("New credential")).toBeDefined();
    const save = named("button", "Save changes", document);
    expect(save?.hasAttribute("disabled")).toBe(true);
  });
});
