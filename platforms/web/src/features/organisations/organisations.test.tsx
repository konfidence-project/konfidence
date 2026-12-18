import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import {
  AdministratorState,
  OrganisationErrorReason,
  OrganisationService,
} from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { act, StrictMode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { App } from "../../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// Noon UTC is the same day in nearly every time zone, so the dates read alike on every machine.
const createdAt = new Date("2026-12-17T12:00:00Z");
const expiresAt = new Date("2026-12-24T12:00:00Z");
const expiredAt = new Date("2026-12-10T12:00:00Z");

type StoredOrganisation = {
  id: string;
  name: string;
  slug: string;
  administrator: string;
  state: AdministratorState;
  expiresAt: Date;
  // Only an active administrator has an account.
  accountId?: string;
  // Members besides the administrator, which a superadmin sees only by the address a person names.
  members?: { accountId: string; email: string }[];
};

const acme: StoredOrganisation = {
  id: "org_01kcp5w0g0e8r9v2m4t6x8z0a1",
  name: "Acme",
  slug: "acme",
  administrator: "ada@acme.example",
  state: AdministratorState.INVITED,
  expiresAt,
};
const globex: StoredOrganisation = {
  id: "org_01kcp5w0g0e8r9v2m4t6x8z0b2",
  name: "Globex",
  slug: "globex",
  administrator: "grace@globex.example",
  state: AdministratorState.INVITED,
  expiresAt,
};
const initech: StoredOrganisation = {
  id: "org_01kcp5w0g0e8r9v2m4t6x8z0c3",
  name: "Initech",
  slug: "initech",
  administrator: "edsger@initech.example",
  state: AdministratorState.INVITE_EXPIRED,
  expiresAt: expiredAt,
};

// Acme after Ada accepted the invite: she is its active administrator.
const acmeWithActiveAdministrator: StoredOrganisation = {
  ...acme,
  state: AdministratorState.ACTIVE,
  accountId: "acc_01kcp5w0g0e8r9v2m4t6x8z0f6",
};

// A link token has 43 characters. The slug inside tells the links of two organisations apart.
function inviteUrl(slug: string): string {
  return `https://konfidence.example.com/invite#${slug.padEnd(43, "x")}`;
}

function resetUrl(key: string): string {
  return `https://konfidence.example.com/reset#${key.padEnd(43, "r")}`;
}

// Acme with Grace, a Developer whom only her address names to a superadmin.
const acmeWithDeveloper: StoredOrganisation = {
  ...acmeWithActiveAdministrator,
  members: [{ accountId: "acc_01kcp5w0g0e8r9v2m4t6x8z0g7", email: "grace@acme.example" }],
};

function organisationMessage(organisation: StoredOrganisation) {
  return {
    id: organisation.id,
    name: organisation.name,
    slug: organisation.slug,
    createTime: timestampFromDate(createdAt),
    administrators: [
      {
        email: organisation.administrator,
        state: organisation.state,
        ...(organisation.accountId
          ? { accountId: organisation.accountId }
          : { inviteExpireTime: timestampFromDate(organisation.expiresAt) }),
      },
    ],
  };
}

function notFound(): ConnectError {
  return new ConnectError("not found", Code.NotFound, undefined, [
    { desc: ErrorInfoSchema, value: { reason: "NOT_FOUND", domain: "konfidence.cloud" } },
  ]);
}

function slugUnavailable(): ConnectError {
  return new ConnectError("this slug is not available", Code.AlreadyExists, undefined, [
    {
      desc: ErrorInfoSchema,
      value: {
        reason: OrganisationErrorReason[OrganisationErrorReason.SLUG_UNAVAILABLE],
        domain: "konfidence.cloud",
      },
    },
  ]);
}

// An installation with a logged-in superadmin. It answers two organisations a page, so a list
// that reads only the first page misses the third one.
function installation(stored: StoredOrganisation[], unavailableSlugs: string[] = []): Transport {
  const organisations = [...stored];
  const pageSize = 2;
  return createRouterTransport(({ service }) => {
    service(AuthService, {
      getSession: () => ({
        session: {
          accountId: "acc_01kcp5w0g0e8r9v2m4t6x8z0d4",
          accountKind: AccountKind.SUPERADMIN,
          name: "Margaret Hamilton",
          email: "margaret@example.com",
          expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
        },
      }),
    });
    service(OrganisationService, {
      listOrganisations: (request) => {
        const start =
          organisations.findIndex((organisation) => organisation.id === request.pageToken) + 1;
        const page = organisations.slice(start, start + pageSize);
        const isLast = start + pageSize >= organisations.length;
        return {
          organisations: page.map(organisationMessage),
          nextPageToken: isLast ? "" : page[page.length - 1].id,
          totalSize: organisations.length,
        };
      },
      getOrganisationBySlug: (request) => {
        const found = organisations.find((organisation) => organisation.slug === request.slug);
        if (!found) throw notFound();
        return { organisation: organisationMessage(found) };
      },
      createOrganisation: (request) => {
        if (unavailableSlugs.includes(request.slug)) throw slugUnavailable();
        const created: StoredOrganisation = {
          id: "org_01kcp5w0g0e8r9v2m4t6x8z0e5",
          name: request.name,
          slug: request.slug,
          administrator: request.administratorEmail,
          state: AdministratorState.INVITED,
          expiresAt,
        };
        organisations.push(created);
        return {
          organisation: organisationMessage(created),
          inviteLink: {
            url: inviteUrl(created.slug),
            email: created.administrator,
            expireTime: timestampFromDate(expiresAt),
          },
        };
      },
      createInviteLink: (request) => {
        const found = organisations.find(
          (organisation) => organisation.id === request.organisationId,
        );
        if (!found) throw notFound();
        found.state = AdministratorState.INVITED;
        found.expiresAt = expiresAt;
        return {
          inviteLink: {
            url: inviteUrl(found.slug),
            email: found.administrator,
            expireTime: timestampFromDate(expiresAt),
          },
        };
      },
    });
    service(MemberService, {
      // A superadmin never holds a membership (member spec §4).
      listMyOrganisations: () => ({ organisations: [] }),
      // The core creates a reset link for any member of that organisation, found by account or by
      // address in any letter case (member spec §4).
      createResetLink: (request) => {
        const found = organisations.find(
          (organisation) => organisation.id === request.organisationId,
        );
        if (!found) throw notFound();
        const people = [
          ...(found.accountId ? [{ accountId: found.accountId, email: found.administrator }] : []),
          ...(found.members ?? []),
        ];
        const { member } = request;
        const person = people.find((candidate) =>
          member.case === "accountId"
            ? candidate.accountId === member.value
            : member.case === "email" && candidate.email === member.value.toLowerCase(),
        );
        if (!person) throw notFound();
        return {
          link: {
            // The key inside tells the links of two members apart.
            url: resetUrl(
              person.email === found.administrator ? found.slug : person.email.split("@")[0],
            ),
            email: person.email,
            expireTime: timestampFromDate(expiresAt),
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

function texts(selector: string): string[] {
  return Array.from(document.querySelectorAll(selector), (element) =>
    (element.textContent ?? "").trim(),
  );
}

function headings(): string[] {
  return texts('h1, h2, h3, h4, h5, h6, [role="heading"]');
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

function textbox(name: string): HTMLInputElement {
  const found = Array.from(document.querySelectorAll<HTMLInputElement>("input")).find(
    (input) => accessibleName(input) === name,
  );
  if (!found) throw new Error(`no textbox named ${name}`);
  return found;
}

// An action is a button or a link, because a person presses both alike.
function action(name: string, within: ParentNode = document): HTMLElement {
  const found = Array.from(
    within.querySelectorAll<HTMLElement>('button, a, [role="button"], [role="link"]'),
  ).find((candidate) => (candidate.textContent ?? "").trim() === name);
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

// React tracks the value of an input itself, so the value goes through the native setter
// before the input event, as a browser does when a person types.
function type(input: HTMLInputElement, value: string): void {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set;
  act(() => {
    setter?.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

// A person sends a form with its submit button, or with Enter in a field.
function submit(field: HTMLInputElement): void {
  const form = field.form;
  if (!form) throw new Error("the field sits in no form");
  const button = form.querySelector<HTMLButtonElement>('button[type="submit"]');
  act(() => (button ? button.click() : form.requestSubmit()));
}

// The address field of "Reset a member" (web spec §9). It may sit behind a button of that name.
async function resetAddressField(): Promise<HTMLInputElement> {
  const opener = Array.from(document.querySelectorAll<HTMLElement>('button, [role="button"]')).find(
    (candidate) => (candidate.textContent ?? "").trim() === "Reset a member",
  );
  if (opener) act(() => opener.click());
  let found: HTMLInputElement | undefined;
  await eventually(() => {
    const inputs = Array.from(document.querySelectorAll<HTMLInputElement>("input"));
    found =
      inputs.find((input) => input.type === "email") ??
      inputs.find((input) => /e-mail|address/i.test(accessibleName(input)));
    if (!found) throw new Error("no address field to reset a member");
  });
  return found as HTMLInputElement;
}

describe("the organisations of an installation", () => {
  let clipboard = "";

  beforeEach(() => {
    clipboard = "";
    // jsdom has no clipboard.
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: {
        writeText: async (text: string) => {
          clipboard = text;
        },
      },
    });
  });

  afterEach(() => {
    close();
    localStorage.clear();
    sessionStorage.clear();
    Reflect.deleteProperty(navigator, "clipboard");
  });

  it("shows a superadmin who creates the first organisation its invite link once, and no link after a reload", async () => {
    const transport = installation([]);
    const history = open("/admin/organisations", transport);
    await eventually(() => expect(headings()).toContain("Create the first organisation"));
    act(() => action("Create organisation").click());

    await eventually(() => expect(mainHeading()).toBe("New organisation"));
    type(textbox("Name"), "Acme");
    await eventually(() => expect(textbox("Address").value).toBe("acme"));
    expect(pageText()).toContain(`${window.location.host}/acme`);
    expect(pageText()).toContain("You cannot change the address later.");
    type(textbox("E-mail address"), "ada@acme.example");
    act(() => action("Create organisation").click());

    await eventually(() => expect(headings()).toContain("Send this link to ada@acme.example"));
    expect(mainHeading()).toBe("Acme");
    expect(pageText()).toContain(inviteUrl("acme"));
    expect(pageText()).toContain("It works once and expires on 24 December 2026.");
    expect(pageText()).toContain("You see this link only now.");
    expect(history.location.href).toBe("/admin/organisations/acme");
    act(() => action("Copy link").click());
    await eventually(() => expect(clipboard).toBe(inviteUrl("acme")));

    reload(transport, history);

    await eventually(() => expect(mainHeading()).toBe("Acme"));
    await eventually(() => expect(pageText()).toContain("ada@acme.example, invited"));
    expect(headings()).not.toContain("Send this link to ada@acme.example");
    expect(pageText()).not.toContain(inviteUrl("acme"));
  });

  it("tells a superadmin who picks an address that is taken so at the address field, and keeps every value", async () => {
    open("/admin/organisations/new", installation([], ["acme-robotics"]));
    await eventually(() => textbox("Name"));
    type(textbox("Name"), "Acme");
    type(textbox("Address"), "acme-robotics");
    type(textbox("E-mail address"), "ada@acme.example");
    act(() => action("Create organisation").click());

    await eventually(() =>
      expect(textOfIds(textbox("Address").getAttribute("aria-describedby"))).toContain(
        "This address is not available.",
      ),
    );
    expect(textbox("Address").getAttribute("aria-invalid")).toBe("true");
    expect(mainHeading()).toBe("New organisation");
    expect(textbox("Name").value).toBe("Acme");
    expect(textbox("Address").value).toBe("acme-robotics");
    expect(textbox("E-mail address").value).toBe("ada@acme.example");
  });

  it("shows a superadmin who asks for a new link in the list that link on the page of the organisation", async () => {
    const history = open("/admin/organisations", installation([acme, globex]));
    await eventually(() => action("New link", row("Globex")));
    act(() => action("New link", row("Globex")).click());

    await eventually(() => expect(headings()).toContain("Send this link to grace@globex.example"));
    expect(mainHeading()).toBe("Globex");
    expect(pageText()).toContain(inviteUrl("globex"));
    expect(history.location.href).toBe("/admin/organisations/globex");
  });

  it("tells a superadmin which invite ran out, and offers a new link for it", async () => {
    open("/admin/organisations", installation([acme, globex, initech]));

    await eventually(() => expect(row("Initech").textContent).toContain("Invite expired"));
    expect(row("Initech").textContent).toContain("edsger@initech.example");
    action("New link", row("Initech"));
    expect(row("Acme").textContent).toContain("Invite open until 24 December");
  });

  it("shows a superadmin only the address, the administrators, and the date of creation of an organisation", async () => {
    open("/admin/organisations/acme", installation([acme]));

    await eventually(() => expect(mainHeading()).toBe("Acme"));
    await eventually(() =>
      expect(texts('dt, [role="term"]')).toEqual(["Address", "Administrators", "Created"]),
    );
    expect(texts('dd, [role="definition"]')).toEqual([
      `${window.location.host}/acme`,
      "ada@acme.example, invited",
      "17 December 2026",
    ]);
  });

  it("shows a superadmin who resets an active administrator the reset link once on the page of the organisation", async () => {
    const transport = installation([acmeWithActiveAdministrator]);
    const history = open("/admin/organisations/acme", transport);
    await eventually(() => expect(pageText()).toContain("ada@acme.example, active"));
    act(() => action("New reset link").click());

    await eventually(() => expect(headings()).toContain("Send this link to ada@acme.example"));
    expect(mainHeading()).toBe("Acme");
    expect(pageText()).toContain(resetUrl("acme"));
    expect(pageText()).toContain("You see this link only now.");
    expect(history.location.href).toBe("/admin/organisations/acme");
    act(() => action("Copy link").click());
    await eventually(() => expect(clipboard).toBe(resetUrl("acme")));

    reload(transport, history);

    await eventually(() => expect(pageText()).toContain("ada@acme.example, active"));
    expect(headings()).not.toContain("Send this link to ada@acme.example");
    expect(pageText()).not.toContain(resetUrl("acme"));
  });

  it("shows a superadmin who resets a member by address the reset link once in the link card", async () => {
    const transport = installation([acmeWithDeveloper]);
    const history = open("/admin/organisations/acme", transport);
    await eventually(() => expect(pageText()).toContain("ada@acme.example, active"));
    const field = await resetAddressField();
    type(field, "grace@acme.example");
    submit(field);

    await eventually(() => expect(pageText()).toContain(resetUrl("grace")));
    expect(headings()).toContain("Send this link to grace@acme.example");
    expect(pageText()).toContain("You see this link only now.");
    expect(history.location.href).toBe("/admin/organisations/acme");

    reload(transport, history);

    await eventually(() => expect(pageText()).toContain("ada@acme.example, active"));
    expect(pageText()).not.toContain(resetUrl("grace"));
  });

  it("tells a superadmin who types an address without a membership so at the field, and shows no link", async () => {
    open("/admin/organisations/acme", installation([acmeWithDeveloper]));
    await eventually(() => expect(pageText()).toContain("ada@acme.example, active"));
    const field = await resetAddressField();
    type(field, "nobody@acme.example");
    submit(field);

    await eventually(() =>
      expect(textOfIds(field.getAttribute("aria-describedby"))).toContain(
        "No member of Acme has this address.",
      ),
    );
    expect(field.value).toBe("nobody@acme.example");
    expect(pageText()).not.toContain("/reset#");
  });

  it("shows a superadmin who opens the address of an organisation a page that does not exist, with the way to the organisations", async () => {
    const history = open("/acme", installation([acmeWithActiveAdministrator]));

    await eventually(() => expect(pageText()).toContain("This page does not exist"));
    expect(pageText()).toContain("Or you have no access to it.");
    expect(document.querySelector('[aria-label="Breadcrumbs"]')).toBeNull();
    act(() => action("Go to organisations").click());

    await eventually(() => expect(mainHeading()).toBe("Organisations"));
    expect(history.location.pathname).toBe("/admin/organisations");
  });
});
