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
  ScanError,
  ScanStatus,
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
const overview = `${applicationsPath}/checkout-api-01kcp5w0g0e8r9v2m4t6x8z0a7`;
const sourcesSettings = `${overview}/settings/sources`;

// The permissions of the built-in roles Developer and Viewer (access spec §6).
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

const northwindGithub = {
  id: "crd_01kcp5w0g0e8r9v2m4t6x8z0c1",
  name: "northwind-github",
  kind: CredentialKind.GITHUB_APP,
  githubAppId: 912345n,
  githubInstallationId: 51234567n,
};
const northwindToken = {
  id: "crd_01kcp5w0g0e8r9v2m4t6x8z0c2",
  name: "northwind-token",
  kind: CredentialKind.PERSONAL_ACCESS_TOKEN,
  githubAppId: 0n,
  githubInstallationId: 0n,
};

// The scan state of a repository, in the shape of repository spec §5.
type Scan = {
  status: ScanStatus;
  scannedAt?: Date;
  nextScanAt?: Date;
  failures: number;
  error: ScanError;
  errorParam: string;
};

type StoredRepository = {
  id: string;
  url: string;
  credentialId: string;
  version: number;
  scan: Scan;
};

const neverScanned = (): Scan => ({
  status: ScanStatus.NEVER_SCANNED,
  failures: 0,
  error: ScanError.UNSPECIFIED,
  errorParam: "",
});

const scannedAt = new Date("2026-12-21T09:41:00Z");
const scanned = (): Scan => ({
  status: ScanStatus.SCANNED,
  scannedAt,
  nextScanAt: new Date("2026-12-21T09:44:00Z"),
  failures: 0,
  error: ScanError.UNSPECIFIED,
  errorParam: "",
});

// checkout-api holds the chart, checkout-values holds the values of two sources.
function checkoutApi(scan: Scan): StoredRepository {
  return {
    id: "rep_01kcp5w0g0e8r9v2m4t6x8z0r1",
    url: "github.com/northwind/checkout-api",
    credentialId: northwindGithub.id,
    version: 1,
    scan,
  };
}
function checkoutValues(scan: Scan): StoredRepository {
  return {
    id: "rep_01kcp5w0g0e8r9v2m4t6x8z0r2",
    url: "github.com/northwind/checkout-values",
    credentialId: northwindGithub.id,
    version: 1,
    scan,
  };
}

// What the core stores about the application checkout-api. `scanCalls` holds the ID of the
// repository of each call to ScanRepository.
type Stored = {
  permissions: string[];
  chart: StoredRepository;
  values: StoredRepository;
  version: number;
  scanCalls: string[];
};

function storedWith(chart: Scan, values: Scan, permissions = developer): Stored {
  return {
    permissions,
    chart: checkoutApi(chart),
    values: checkoutValues(values),
    version: 1,
    scanCalls: [],
  };
}

function scanStateMessage(scan: Scan) {
  return {
    status: scan.status,
    scannedAt: scan.scannedAt && timestampFromDate(scan.scannedAt),
    nextScanAt: scan.nextScanAt && timestampFromDate(scan.nextScanAt),
    failures: scan.failures,
    error: scan.error,
    errorParam: scan.errorParam,
  };
}

// The API as a member of the project Payments sees it.
function installation(stored: Stored): Transport {
  const repositories = () => [stored.chart, stored.values];
  const repositoryMessage = (repository: StoredRepository) => ({
    id: repository.id,
    projectId: payments.id,
    url: repository.url,
    credentialId: repository.credentialId,
    etag: String(repository.version),
    scanState: scanStateMessage(repository.scan),
  });
  const credentialMessage = (credential: typeof northwindGithub) => ({
    ...credential,
    projectId: payments.id,
    etag: "1",
  });
  const source = (role: SourceRole, repository: StoredRepository, paths: string[]) => ({
    role,
    kind: SourceKind.GIT,
    repositoryId: repository.id,
    ref: { case: "branch" as const, value: "main" },
    paths,
    scanState: scanStateMessage(repository.scan),
  });
  const applicationMessage = () => ({
    id: applicationId,
    projectId: payments.id,
    name: "checkout-api",
    description: "Card checkout for the EU shops",
    sources: [
      source(SourceRole.CHART, stored.chart, ["deploy/chart"]),
      source(SourceRole.VALUES, stored.values, ["values/prod.yaml"]),
      source(SourceRole.VALUES, stored.values, ["values/eu.yaml"]),
    ],
    graph: {
      rings: [{ name: "dev", landscapeGroupIds: ["lsg_01kcp5w0g0e8r9v2m4t6x8z0g1"] }],
      edges: [],
    },
    createTime: timestampFromDate(new Date("2026-12-18T09:00:00Z")),
    etag: String(stored.version),
  });
  const scanning = (repository: StoredRepository) => {
    repository.scan = { ...repository.scan, status: ScanStatus.SCANNING };
  };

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
        permissions: request.projectId === "" ? [] : stored.permissions,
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
        repositories: repositories().map(repositoryMessage),
        totalSize: 2,
      }),
      updateRepository: (request) => {
        const repository = repositories().find((known) => known.id === request.repository?.id);
        if (!repository) throw apiError(Code.NotFound, "NOT_FOUND");
        if (request.repository?.etag !== String(repository.version)) {
          throw apiError(Code.Aborted, "STALE_ETAG");
        }
        if (request.repository.credentialId !== repository.credentialId) {
          // A new credential starts a scan at once (repository spec §6).
          scanning(repository);
        }
        repository.credentialId = request.repository.credentialId;
        repository.version += 1;
        return { repository: repositoryMessage(repository) };
      },
      scanRepository: (request) => {
        if (!stored.permissions.includes("application.edit")) {
          throw apiError(Code.PermissionDenied, "PERMISSION_DENIED");
        }
        const repository = repositories().find((known) => known.id === request.repositoryId);
        if (!repository) throw apiError(Code.NotFound, "NOT_FOUND");
        stored.scanCalls.push(repository.id);
        scanning(repository);
        return { repository: repositoryMessage(repository) };
      },
      listCredentials: () => ({
        credentials: [northwindGithub, northwindToken].map(credentialMessage),
        totalSize: 2,
      }),
    });
    service(ApplicationService, {
      listApplications: () => ({ applications: [applicationMessage()], totalSize: 1 }),
      getApplication: (request) => {
        if (request.applicationId !== applicationId) throw apiError(Code.NotFound, "NOT_FOUND");
        return { application: applicationMessage() };
      },
      replaceSources: (request) => {
        if (request.etag !== String(stored.version)) throw apiError(Code.Aborted, "STALE_ETAG");
        stored.version += 1;
        return { application: applicationMessage() };
      },
      getDraft: () => ({}),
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

async function eventually<T>(check: () => T, timeoutMs = 3000): Promise<T> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    try {
      return check();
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

function textOf(element: Element): string {
  return (element.textContent ?? "").replace(/\s+/g, " ").trim();
}

// Times show in the time zone of the browser (web spec §9p).
function hhmm(time: Date): string {
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${pad(time.getHours())}:${pad(time.getMinutes())}`;
}

// A card is a section headed by its title.
function card(title: string): HTMLElement {
  const found = Array.from(document.querySelectorAll<HTMLElement>("section")).find(
    (section) => textOf(section.querySelector("h2") ?? section) === title,
  );
  if (!found) throw new Error(`no card ${title}`);
  return found;
}

// The overview lists each source as an entry of the card "Sources", in the order of the API.
function sourceEntries(): HTMLElement[] {
  const entries = Array.from(card("Sources").querySelectorAll<HTMLElement>("li"));
  if (entries.length !== 3) throw new Error(`${entries.length} sources instead of 3`);
  return entries;
}

// On Sources, each values source is the element that holds its path and no path of another source.
function valuesSourceEntries(): HTMLElement[] {
  const values = card("Values sources");
  const paths = ["values/prod.yaml", "values/eu.yaml"];
  return paths.map((path) => {
    const others = paths.filter((other) => other !== path);
    let entry = Array.from(values.querySelectorAll<HTMLElement>("*")).find(
      (element) => element.children.length === 0 && textOf(element).includes(path),
    );
    if (!entry) throw new Error(`no values source ${path}`);
    for (;;) {
      const parent: HTMLElement | null = entry.parentElement;
      if (!parent || parent === values) break;
      if (others.some((other) => textOf(parent).includes(other))) break;
      entry = parent;
    }
    return entry;
  });
}

function occurrences(text: string, part: RegExp): number {
  return (text.match(new RegExp(part.source, `${part.flags.replace("g", "")}g`)) ?? []).length;
}

function scanNow(within: ParentNode): HTMLButtonElement | undefined {
  return Array.from(within.querySelectorAll<HTMLButtonElement>("button")).find(
    (button) => textOf(button) === "Scan now",
  );
}

function isDisabled(button: HTMLButtonElement): boolean {
  return button.disabled || button.getAttribute("aria-disabled") === "true";
}

function press(button: HTMLElement | undefined, name: string): void {
  if (!button) throw new Error(`no button ${name}`);
  act(() => button.click());
}

// A select is a button that opens a list. The chart source stands first on the page.
function credentialSelect(): HTMLElement {
  const found = document.querySelector<HTMLElement>('button[aria-haspopup="listbox"]');
  if (!found) throw new Error("no select named Credential");
  return found;
}

async function chooseCredential(name: string): Promise<void> {
  act(() => credentialSelect().click());
  const option = await eventually(() => {
    const found = Array.from(document.querySelectorAll<HTMLElement>('[role="option"]')).find(
      (candidate) => textOf(candidate).startsWith(name),
    );
    if (!found) throw new Error(`no option ${name}`);
    return found;
  });
  act(() => option.click());
}

afterEach(() => {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
});

describe("the scan state of the sources of an application", () => {
  it("shows each source as waiting for its first scan when a Developer opens an application before its first scan", async () => {
    open(overview, installation(storedWith(neverScanned(), neverScanned())));

    const entries = await eventually(() => {
      const found = sourceEntries();
      for (const entry of found) expect(textOf(entry)).toContain("waiting for first scan");
      return found;
    });
    for (const entry of entries) expect(textOf(entry)).not.toMatch(/scanned \d\d:\d\d/);
  });

  it("shows the source of a repository whose credential stopped working as failed with its cause, and the other sources stay scanned", async () => {
    const nextScanAt = new Date("2026-12-21T09:59:00Z");
    const refused: Scan = {
      status: ScanStatus.FAILING,
      scannedAt,
      nextScanAt,
      failures: 2,
      error: ScanError.CREDENTIAL_REFUSED,
      errorParam: "",
    };
    open(overview, installation(storedWith(refused, scanned())));

    const [chart, ...values] = await eventually(() => {
      const found = sourceEntries();
      expect(textOf(found[0])).toContain("scan failed");
      return found;
    });

    // The line starts with a capital letter, as Figma shows (D-1262).
    expect(textOf(chart)).toContain(
      `The credential cannot read the repository · 2 failures in a row · next scan ${hhmm(nextScanAt)}`,
    );
    for (const entry of values) {
      expect(textOf(entry)).toContain(`scanned ${hhmm(scannedAt)}`);
      expect(textOf(entry)).not.toContain("scan failed");
      expect(textOf(entry)).not.toMatch(/cannot read the repository/i);
    }
    expect(textOf(chart)).not.toContain(`scanned ${hhmm(scannedAt)}`);
  });

  it("shows a repository that failed three times in a row as slowed, with the cause, the failures, and the time of the next scan", async () => {
    const nextScanAt = new Date("2026-12-21T09:56:00Z");
    const slowed: Scan = {
      status: ScanStatus.SLOWED,
      scannedAt,
      nextScanAt,
      failures: 3,
      error: ScanError.LIMIT_EXCEEDED,
      errorParam: "limits.repositorySize",
    };
    open(overview, installation(storedWith(slowed, scanned())));

    await eventually(() => expect(textOf(sourceEntries()[0])).toContain("scans slowed"));

    const [chart, ...values] = sourceEntries();
    expect(textOf(chart)).toContain(
      `The repository exceeds the limit limits.repositorySize · 3 failures in a row · next scan ${hhmm(nextScanAt)}`,
    );
    for (const entry of values) expect(textOf(entry)).not.toMatch(/exceeds the limit/i);
  });

  it("shows the ref of each source as given, without a prefix", async () => {
    open(overview, installation(storedWith(scanned(), scanned())));

    const entries = await eventually(() => {
      const found = sourceEntries();
      for (const entry of found) expect(textOf(entry)).toContain(`scanned ${hhmm(scannedAt)}`);
      return found;
    });
    for (const entry of entries) {
      expect(textOf(entry)).not.toContain("branch main");
      expect(textOf(entry)).toContain("· main");
    }
  });

  it("starts one scan per repository when a Developer presses Scan now, shows each source scanning, and keeps the button disabled until the scans end", async () => {
    const stored = storedWith(scanned(), scanned());
    open(overview, installation(stored));
    const button = await eventually(() => {
      const found = scanNow(card("Sources"));
      expect(found).toBeDefined();
      return found as HTMLButtonElement;
    });

    press(button, "Scan now");

    await eventually(() => {
      for (const entry of sourceEntries()) expect(textOf(entry)).toContain("scanning");
    });
    expect([...stored.scanCalls].sort()).toEqual([stored.chart.id, stored.values.id].sort());
    expect(isDisabled(scanNow(card("Sources")) as HTMLButtonElement)).toBe(true);

    // The page reads the application again every 5 s while a source scans (web spec §9p).
    await wait(1000);
    expect(isDisabled(scanNow(card("Sources")) as HTMLButtonElement)).toBe(true);

    const endedAt = new Date("2026-12-21T09:52:00Z");
    stored.chart.scan = { ...scanned(), scannedAt: endedAt };
    stored.values.scan = { ...scanned(), scannedAt: endedAt };

    await eventually(() => {
      for (const entry of sourceEntries()) {
        expect(textOf(entry)).toContain(`scanned ${hhmm(endedAt)}`);
      }
      expect(isDisabled(scanNow(card("Sources")) as HTMLButtonElement)).toBe(false);
    }, 8000);
    expect(stored.scanCalls).toHaveLength(2);
  }, 15000);

  it("shows a Viewer the scan state of each source, and no Scan now", async () => {
    open(overview, installation(storedWith(scanned(), scanned(), viewer)));

    await eventually(() => {
      for (const entry of sourceEntries()) {
        expect(textOf(entry)).toContain(`scanned ${hhmm(scannedAt)}`);
      }
    });
    expect(scanNow(document)).toBeUndefined();
  });

  it("shows on Sources the cause of a failing chart repository once, beside its pill", async () => {
    const slowed: Scan = {
      status: ScanStatus.SLOWED,
      scannedAt,
      nextScanAt: new Date("2026-12-21T09:56:00Z"),
      failures: 3,
      error: ScanError.CREDENTIAL_REFUSED,
      errorParam: "",
    };
    open(sourcesSettings, installation(storedWith(slowed, scanned())));

    const chart = await eventually(() => {
      const found = card("Chart source");
      expect(textOf(found)).toContain("scans slowed");
      return found;
    });
    expect(occurrences(textOf(chart), /the credential cannot read the repository/i)).toBe(1);
  });

  it("shows on Sources the scan state of every values source, and the cause of a failing values repository", async () => {
    const nextScanAt = new Date("2026-12-21T09:47:00Z");
    const notFound: Scan = {
      status: ScanStatus.FAILING,
      scannedAt,
      nextScanAt,
      failures: 1,
      error: ScanError.REPOSITORY_NOT_FOUND,
      errorParam: "",
    };
    open(sourcesSettings, installation(storedWith(scanned(), notFound)));
    await eventually(() => expect(textOf(card("Chart source"))).toContain("scanned"));

    const entries = await eventually(() => {
      const found = valuesSourceEntries();
      for (const entry of found) expect(textOf(entry)).toContain("scan failed");
      return found;
    });
    for (const entry of entries) {
      expect(textOf(entry)).toMatch(
        new RegExp(
          `the repository does not exist, or the credential cannot see it · 1 failure in a row · next scan ${hhmm(nextScanAt)}`,
          "i",
        ),
      );
    }
    expect(textOf(card("Chart source"))).not.toMatch(/does not exist/i);
  });

  it("tells a Developer who saved a new credential on Sources that the chart source scans with it", async () => {
    const stored = storedWith(scanned(), scanned());
    open(sourcesSettings, installation(stored));
    await eventually(() => expect(textOf(credentialSelect())).toContain("northwind-github"));

    await chooseCredential("northwind-token");
    const save = Array.from(document.querySelectorAll<HTMLButtonElement>("button")).find(
      (button) => textOf(button) === "Save changes",
    );
    press(save, "Save changes");

    await eventually(() =>
      expect(textOf(card("Chart source"))).toContain("Scanning with the new credential"),
    );
    expect(stored.chart.credentialId).toBe(northwindToken.id);
  });
});
