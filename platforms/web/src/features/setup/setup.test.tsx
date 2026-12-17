import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { OrganisationService } from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { SetupPhase, SetupService } from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import {
  LinkKind,
  SuperadminService,
} from "kden-api/konfidence/superadmin/v1alpha1/superadmin_service_pb";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "../../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// A token has 43 characters of base64url (setup spec §5).
const token = "Q2xhaW1lZC1ieS1ub2JvZHktYmVmb3JlLXRoZS1zZXR";
const newerToken = "QS1uZXdlci1saW5rLWZvci10aGUtc2FtZS1zZXR1cC0";

// The core names the reason of a failure in an ErrorInfo (public API spec §10).
function apiError(code: Code, reason: string): ConnectError {
  return new ConnectError(reason, code, undefined, [
    { desc: ErrorInfoSchema, value: { reason, domain: "konfidence.cloud" } },
  ]);
}

// The session cookie stays invisible to the page, so the browser only has one or has none.
type Browser = { hasSession: boolean };

function requireSession(browser: Browser): void {
  if (!browser.hasSession) throw apiError(Code.Unauthenticated, "UNAUTHENTICATED");
}

function sessionOf(browser: Browser) {
  requireSession(browser);
  return {
    session: {
      accountId: "acc_ada",
      accountKind: AccountKind.SUPERADMIN,
      name: "Ada Lovelace",
      email: "ada@example.com",
      expireTime: timestampFromDate(new Date(Date.now() + 12 * 60 * 60 * 1000)),
    },
  };
}

// An installation without a superadmin. The finished setup logs the browser in (D-632).
// beforeBegin lets a test delay or refuse the first call of the form.
function installationBeforeSetup(
  finishedWith: string[] = [],
  beforeBegin: (token: string) => Promise<void> = async () => {},
): Transport {
  const browser: Browser = { hasSession: false };
  return createRouterTransport(({ service }) => {
    service(SetupService, {
      getSetupState: () => {
        if (browser.hasSession) throw apiError(Code.NotFound, "SETUP_CLOSED");
        return { setupState: { phase: SetupPhase.REQUIRED } };
      },
      beginSetup: async (request) => {
        await beforeBegin(request.token);
        return { creationOptionsJson: "{}" };
      },
      finishSetup: (request) => {
        finishedWith.push(request.token);
        browser.hasSession = true;
        return {};
      },
    });
    service(AuthService, { getSession: () => sessionOf(browser) });
    service(OrganisationService, {
      listOrganisations: () => {
        requireSession(browser);
        return { organisations: [], totalSize: 0 };
      },
    });
  });
}

type NewSuperadmin = { name: string; email: string };

// An installation with a superadmin. The link of the test is of the given kind.
function installationAfterSetup(kind: LinkKind, joined: NewSuperadmin[] = []): Transport {
  const browser: Browser = { hasSession: false };
  let begun: NewSuperadmin | undefined;
  function requireSuperadminLink(sent: string): void {
    if (kind !== LinkKind.SUPERADMIN || sent !== token) {
      throw apiError(Code.FailedPrecondition, "SUPERADMIN_LINK_INVALID");
    }
  }
  return createRouterTransport(({ service }) => {
    service(SetupService, {
      getSetupState: () => {
        throw apiError(Code.NotFound, "SETUP_CLOSED");
      },
    });
    service(SuperadminService, {
      checkLink: (request) => {
        if (request.token !== token) {
          throw apiError(Code.FailedPrecondition, "SUPERADMIN_LINK_INVALID");
        }
        return { kind };
      },
      beginSuperadmin: (request) => {
        requireSuperadminLink(request.token);
        begun = { name: request.name, email: request.email };
        return { creationOptionsJson: "{}" };
      },
      finishSuperadmin: (request) => {
        requireSuperadminLink(request.token);
        if (!begun) throw apiError(Code.FailedPrecondition, "SUPERADMIN_PASSKEY_INVALID");
        joined.push(begun);
        browser.hasSession = true;
        return {};
      },
    });
    service(AuthService, { getSession: () => sessionOf(browser) });
    service(OrganisationService, {
      listOrganisations: () => {
        requireSession(browser);
        return { organisations: [], totalSize: 0 };
      },
    });
  });
}

let root: Root | undefined;

// open returns the history, whose location is what the address bar of a browser shows.
// The last of several addresses is the open one. The others are the pages before it.
function open(addresses: string[], transport: Transport): RouterHistory {
  const history = createMemoryHistory({ initialEntries: addresses });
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

function pageText(): string {
  return document.body.textContent ?? "";
}

function accessibleName(element: HTMLElement): string {
  const labelledBy = element.getAttribute("aria-labelledby");
  if (labelledBy) {
    return labelledBy
      .split(/\s+/)
      .map((id) => document.getElementById(id)?.textContent ?? "")
      .join(" ")
      .trim();
  }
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

function button(name: string): HTMLButtonElement {
  const found = Array.from(
    document.querySelectorAll<HTMLButtonElement>('button, [role="button"]'),
  ).find((candidate) => accessibleName(candidate) === name);
  if (!found) throw new Error(`no button named ${name}`);
  return found;
}

function buttonOrLink(name: string): HTMLElement {
  const found = Array.from(
    document.querySelectorAll<HTMLElement>('button, [role="button"], a[href], [role="link"]'),
  ).find((candidate) => accessibleName(candidate) === name);
  if (!found) throw new Error(`no button or link named ${name}`);
  return found;
}

// The page shows its heading while it still loads, so a person can type only once the form is there.
async function formIsOpen(): Promise<void> {
  await eventually(() => expect(mainHeading()).toBe("Set up Konfidence"));
  await eventually(() => textbox("Name"));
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

function submitForm(name: string, email: string): void {
  type(textbox("Name"), name);
  type(textbox("E-mail address"), email);
  act(() => button("Create passkey").click());
}

describe("the setup page", () => {
  beforeEach(() => {
    // jsdom has no WebAuthn. These stubs stand in for the browser and its passkey dialog.
    vi.stubGlobal("PublicKeyCredential", {
      parseCreationOptionsFromJSON: (options: unknown) => options,
      parseRequestOptionsFromJSON: (options: unknown) => options,
    });
    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: {
        create: async () => ({ toJSON: () => ({ id: "credential", type: "public-key" }) }),
        get: async () => null,
      },
    });
  });

  afterEach(() => {
    act(() => root?.unmount());
    root = undefined;
    document.body.innerHTML = "";
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, "credentials");
  });

  it("opens the empty list of organisations, without a second login, for a person who finishes the setup with a passkey", async () => {
    const history = open([`/setup#${token}`], installationBeforeSetup());

    await formIsOpen();
    submitForm("Ada Lovelace", "ada@example.com");

    await eventually(() => expect(mainHeading()).toBe("Organisations"));
    await eventually(() => expect(pageText()).toContain("Create the first organisation"));
    expect(history.location.pathname).toBe("/admin/organisations");
  });

  it("tells a person who submits the form with an expired link that the link does not work and how to get a new one", async () => {
    open(
      [`/setup#${token}`],
      installationBeforeSetup([], async () => {
        throw apiError(Code.FailedPrecondition, "SETUP_LINK_INVALID");
      }),
    );

    await formIsOpen();
    submitForm("Ada Lovelace", "ada@example.com");

    await eventually(() => expect(mainHeading()).toBe("This setup link does not work"));
    expect(pageText()).toContain("konfidence superadmin invite");
  });

  it("takes the token out of the address bar of a person who opens a setup link, and still finishes the setup with it", async () => {
    const finishedWith: string[] = [];
    const history = open([`/setup#${token}`], installationBeforeSetup(finishedWith));

    await formIsOpen();
    expect(history.location.href).toBe("/setup");
    expect(history.location.hash).toBe("");

    submitForm("Ada Lovelace", "ada@example.com");

    await eventually(() => expect(mainHeading()).toBe("Organisations"));
    expect(finishedWith).toEqual([token]);
  });

  it("shows no token to a person who opens a setup link and goes back", async () => {
    const history = open(["/setup", `/setup#${token}`], installationBeforeSetup());
    await formIsOpen();
    await eventually(() => expect(history.location.href).toBe("/setup"));

    // The page could clean an address with a token right after it showed, so every address counts.
    const shown: string[] = [];
    const stopWatching = history.subscribe(({ location }) => shown.push(location.href));
    act(() => history.back());
    await eventually(() => expect(shown).not.toEqual([]));
    stopWatching();

    expect(shown[0]).toBe("/setup");
    expect(shown.join(" ")).not.toContain(token);
  });

  it("keeps the form of a new setup link when a late answer for the old link arrives", async () => {
    let oldLinkSubmitted = false;
    let answerOldLink = () => {};
    const lateAnswer = new Promise<void>((resolve) => {
      answerOldLink = resolve;
    });
    const history = open(
      [`/setup#${token}`],
      installationBeforeSetup([], async (sent) => {
        if (sent !== token) return;
        oldLinkSubmitted = true;
        await lateAnswer;
        throw apiError(Code.FailedPrecondition, "SETUP_LINK_INVALID");
      }),
    );
    await formIsOpen();
    submitForm("Ada Lovelace", "ada@example.com");
    await eventually(() => expect(oldLinkSubmitted).toBe(true));

    act(() => history.push(`/setup#${newerToken}`));
    await eventually(() => expect(button("Create passkey").disabled).toBe(false));

    // The answer needs a moment to reach the page. Only then can the page wrongly react to it.
    await act(async () => {
      answerOldLink();
      await new Promise((resolve) => setTimeout(resolve, 50));
    });

    expect(mainHeading()).toBe("Set up Konfidence");
    expect(button("Create passkey").disabled).toBe(false);
  });

  it("creates no passkey for an old setup link that answers late, after a person opened a new one", async () => {
    let oldLinkSubmitted = false;
    let answerOldLink = () => {};
    const lateAnswer = new Promise<void>((resolve) => {
      answerOldLink = resolve;
    });
    const finishedWith: string[] = [];
    const history = open(
      [`/setup#${token}`],
      installationBeforeSetup(finishedWith, async (sent) => {
        if (sent !== token) return;
        oldLinkSubmitted = true;
        await lateAnswer;
      }),
    );
    await formIsOpen();
    submitForm("Ada Lovelace", "ada@example.com");
    await eventually(() => expect(oldLinkSubmitted).toBe(true));
    act(() => history.push(`/setup#${newerToken}`));
    await eventually(() => expect(button("Create passkey").disabled).toBe(false));

    await act(async () => {
      answerOldLink();
      await new Promise((resolve) => setTimeout(resolve, 50));
    });

    expect(finishedWith).toEqual([]);
    expect(mainHeading()).toBe("Set up Konfidence");
    submitForm("Ada Lovelace", "ada@example.com");
    await eventually(() => expect(finishedWith).toEqual([newerToken]));
  });

  it("tells a person who opens a setup link after the setup that the installation is set up, and offers the login", async () => {
    const history = open([`/setup#${token}`], installationAfterSetup(LinkKind.SETUP));

    await eventually(() => expect(mainHeading()).toBe("Konfidence is set up"));
    act(() => buttonOrLink("Log in").click());

    await eventually(() => expect(mainHeading()).toBe("Log in"));
    expect(history.location.pathname).toBe("/login");
  });

  it("creates the account of a second superadmin who opens an invite, and opens the list of organisations", async () => {
    const joined: NewSuperadmin[] = [];
    const history = open([`/setup#${token}`], installationAfterSetup(LinkKind.SUPERADMIN, joined));

    await formIsOpen();
    submitForm("Grace Hopper", "grace@example.com");

    await eventually(() => expect(mainHeading()).toBe("Organisations"));
    expect(history.location.pathname).toBe("/admin/organisations");
    expect(joined).toEqual([{ name: "Grace Hopper", email: "grace@example.com" }]);
  });

  it("names the command that prints a setup link to a person who opens /setup without a token", async () => {
    open(["/setup"], installationBeforeSetup());

    await eventually(() => expect(mainHeading()).toBe("A setup link is needed"));
    expect(pageText()).toContain("konfidence superadmin invite");
  });
});
