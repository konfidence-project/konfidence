import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { SuperadminService } from "kden-api/konfidence/superadmin/v1alpha1/superadmin_service_pb";
import { act, StrictMode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it } from "vitest";
import { App } from "../../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// Noon UTC is the same day in nearly every time zone, so the date reads alike on every machine.
const linkExpiresAt = new Date("2026-12-18T12:00:00Z");

const ada = {
  id: "acc_01kcp5w0g0e8r9v2m4t6x8z0a1",
  name: "Ada Lovelace",
  email: "ada@example.com",
};
const grace = {
  id: "acc_01kcp5w0g0e8r9v2m4t6x8z0b2",
  name: "Grace Hopper",
  email: "grace@example.com",
};
const edsger = {
  id: "acc_01kcp5w0g0e8r9v2m4t6x8z0c3",
  name: "Edsger Dijkstra",
  email: "edsger@example.com",
};
const superadmins = [ada, grace, edsger];

// A link token has 43 characters.
const superadminUrl = `https://konfidence.example.com/setup#${"invite".padEnd(43, "x")}`;
function resetUrl(superadminId: string): string {
  return `https://konfidence.example.com/reset#${superadminId.padEnd(43, "x")}`;
}

// An installation with three superadmins, where Ada is logged in. It answers two superadmins
// a page, so a list that reads only the first page misses Edsger.
function installation(): Transport {
  const pageSize = 2;
  return createRouterTransport(({ service }) => {
    service(AuthService, {
      getSession: () => ({
        session: {
          accountId: ada.id,
          accountKind: AccountKind.SUPERADMIN,
          name: ada.name,
          email: ada.email,
          expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
        },
      }),
    });
    service(SuperadminService, {
      listSuperadmins: (request) => {
        const start = superadmins.findIndex(({ id }) => id === request.pageToken) + 1;
        const page = superadmins.slice(start, start + pageSize);
        const isLast = start + pageSize >= superadmins.length;
        return {
          superadmins: page,
          nextPageToken: isLast ? "" : page[page.length - 1].id,
          totalSize: superadmins.length,
        };
      },
      createSuperadminLink: () => ({
        link: { url: superadminUrl, expireTime: timestampFromDate(linkExpiresAt) },
      }),
      createResetLink: (request) => {
        if (!superadmins.some(({ id }) => id === request.superadminId)) {
          throw new ConnectError("not found", Code.NotFound, undefined, [
            { desc: ErrorInfoSchema, value: { reason: "NOT_FOUND", domain: "konfidence.cloud" } },
          ]);
        }
        return {
          link: {
            url: resetUrl(request.superadminId),
            expireTime: timestampFromDate(linkExpiresAt),
          },
        };
      },
    });
  });
}

let root: Root | undefined;

function render(transport: Transport, history: RouterHistory): void {
  const container = document.createElement("div");
  document.body.append(container);
  act(() => {
    root = createRoot(container);
    // Strict Mode, as main.tsx has it.
    root.render(
      <StrictMode>
        <App transport={transport} history={history} />
      </StrictMode>,
    );
  });
}

function close(): void {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
}

// open returns the history, whose location is what the address bar of a browser shows.
function open(url: string, transport: Transport): RouterHistory {
  const history = createMemoryHistory({ initialEntries: [url] });
  render(transport, history);
  return history;
}

// A reload drops the page. A browser keeps the history entry with its state, and the storage.
function reload(transport: Transport, history: RouterHistory): void {
  close();
  render(transport, history);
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

function headings(): string[] {
  return Array.from(
    document.querySelectorAll('h1, h2, h3, h4, h5, h6, [role="heading"]'),
    (heading) => (heading.textContent ?? "").trim(),
  );
}

function pageText(): string {
  return document.body.textContent ?? "";
}

// An action is a button or a link, because a person presses both alike.
function actions(within: ParentNode = document): HTMLElement[] {
  return Array.from(
    within.querySelectorAll<HTMLElement>('button, a, [role="button"], [role="link"]'),
  );
}

function label(element: HTMLElement): string {
  return (element.textContent ?? "").trim();
}

function action(name: string, within: ParentNode = document): HTMLElement {
  const found = actions(within).find((candidate) => label(candidate) === name);
  if (!found) throw new Error(`no button or link named ${name}`);
  return found;
}

function row(name: string): HTMLElement {
  const found = Array.from(document.querySelectorAll<HTMLElement>('tr, [role="row"]')).find(
    (candidate) => (candidate.textContent ?? "").includes(name),
  );
  if (!found) throw new Error(`no row with ${name}`);
  return found;
}

describe("the superadmins of an installation", () => {
  afterEach(() => {
    close();
    localStorage.clear();
    sessionStorage.clear();
  });

  it("shows a superadmin every superadmin, and offers a new passkey link only for the others", async () => {
    open("/admin/settings/superadmins", installation());

    await eventually(() => expect(mainHeading()).toBe("Superadmins"));
    await eventually(() => row("Edsger Dijkstra"));
    expect(row("Ada Lovelace").textContent).toContain("ada@example.com");
    expect(row("Ada Lovelace").textContent).toContain("You");
    expect(actions(row("Ada Lovelace")).map(label)).not.toContain("New passkey link");
    for (const other of [grace, edsger]) {
      expect(row(other.name).textContent).toContain(other.email);
      expect(row(other.name).textContent).toContain("Active");
      expect(actions(row(other.name)).map(label)).toContain("New passkey link");
    }
  });

  it("shows a superadmin who invites another one the link once, and no link after a reload", async () => {
    const transport = installation();
    const history = open("/admin/settings/superadmins", transport);
    await eventually(() => action("Invite superadmin"));
    act(() => action("Invite superadmin").click());

    await eventually(() => expect(headings()).toContain("Send this link to the new superadmin"));
    expect(pageText()).toContain(superadminUrl);
    expect(pageText()).toContain("It works once and expires on 18 December 2026.");
    expect(history.location.href).toBe("/admin/settings/superadmins");

    reload(transport, history);

    await eventually(() => row("Grace Hopper"));
    expect(pageText()).not.toContain(superadminUrl);
  });

  it("shows a superadmin who helps another one with a lost passkey the new link in place of an earlier one", async () => {
    open("/admin/settings/superadmins", installation());
    await eventually(() => row("Grace Hopper"));
    act(() => action("Invite superadmin").click());
    await eventually(() => expect(pageText()).toContain(superadminUrl));

    act(() => action("New passkey link", row("Grace Hopper")).click());

    await eventually(() => expect(headings()).toContain("Send this link to grace@example.com"));
    expect(pageText()).toContain(resetUrl(grace.id));
    expect(pageText()).not.toContain(superadminUrl);
  });
});
