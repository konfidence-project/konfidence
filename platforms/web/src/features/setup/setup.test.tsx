import { BinaryWriter, WireType } from "@bufbuild/protobuf/wire";
import { Code, ConnectError, createRouterTransport, type Transport } from "@connectrpc/connect";
import { createMemoryHistory, type RouterHistory } from "@tanstack/react-router";
import {
  SetupErrorReason,
  SetupPhase,
  SetupService,
} from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "../../App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// A token has the shape of BeginSetupRequest.token: 43 characters of base64url.
const token = "Q2xhaW1lZC1ieS1ub2JvZHktYmVmb3JlLXRoZS1zZXR";

// The core answers each setup failure with a code and an ErrorInfo that names the reason
// (setup spec §6, public API spec §10). The detail is encoded by hand, because kden-api
// carries no schema for google.rpc.ErrorInfo.
function setupError(code: Code, reason: SetupErrorReason): ConnectError {
  const err = new ConnectError(`setup: ${SetupErrorReason[reason]}`, code);
  const errorInfo = new BinaryWriter()
    .tag(1, WireType.LengthDelimited)
    .string(SetupErrorReason[reason])
    .tag(2, WireType.LengthDelimited)
    .string("konfidence.cloud")
    .finish();
  err.details.push({ type: "google.rpc.ErrorInfo", value: errorInfo });
  return err;
}

let root: Root | undefined;

// open returns the history, whose location is what the address bar of a browser shows.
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

describe("the setup page", () => {
  beforeEach(() => {
    // jsdom has no WebAuthn. The page needs these three calls (plan, UI test hooks).
    vi.stubGlobal("PublicKeyCredential", {
      parseCreationOptionsFromJSON: vi.fn((options: unknown) => options),
    });
    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: {
        create: vi.fn(async () => ({
          toJSON: () => ({ id: "credential", type: "public-key" }),
        })),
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

  it("tells a person who submits the form with an expired link that the link does not work and how to get a new one", async () => {
    open(
      `/setup#${token}`,
      createRouterTransport(({ service }) => {
        service(SetupService, {
          getSetupState: () => ({ setupState: { phase: SetupPhase.REQUIRED } }),
          beginSetup: () => {
            throw setupError(Code.FailedPrecondition, SetupErrorReason.SETUP_LINK_INVALID);
          },
        });
      }),
    );

    await formIsOpen();
    type(textbox("Name"), "Ada Lovelace");
    type(textbox("E-mail address"), "ada@example.com");
    act(() => button("Create passkey").click());

    await eventually(() => expect(mainHeading()).toBe("This setup link does not work"));
    expect(pageText()).toContain("konfidence superadmin invite");
  });

  it("takes the token out of the address bar of a person who opens a setup link, and still finishes the setup with it", async () => {
    const sentTokens: string[] = [];
    const history = open(
      `/setup#${token}`,
      createRouterTransport(({ service }) => {
        service(SetupService, {
          getSetupState: () => ({ setupState: { phase: SetupPhase.REQUIRED } }),
          beginSetup: (request) => {
            sentTokens.push(request.token);
            return { creationOptionsJson: "{}" };
          },
          finishSetup: (request) => {
            sentTokens.push(request.token);
            return {};
          },
        });
      }),
    );

    await formIsOpen();
    expect(history.location.href).toBe("/setup");
    expect(history.location.hash).toBe("");

    type(textbox("Name"), "Ada Lovelace");
    type(textbox("E-mail address"), "ada@example.com");
    act(() => button("Create passkey").click());

    await eventually(() => expect(mainHeading()).toBe("Konfidence is set up"));
    expect(sentTokens).toEqual([token, token]);
  });

  it("tells a person who opens a setup link after the setup that the installation is set up", async () => {
    open(
      `/setup#${token}`,
      createRouterTransport(({ service }) => {
        service(SetupService, {
          getSetupState: () => {
            throw setupError(Code.NotFound, SetupErrorReason.SETUP_CLOSED);
          },
        });
      }),
    );

    await eventually(() => expect(mainHeading()).toBe("Konfidence is set up"));
  });

  it("names the command that prints a setup link to a person who opens /setup without a token", async () => {
    open(
      "/setup",
      createRouterTransport(({ service }) => {
        service(SetupService, {
          getSetupState: () => ({ setupState: { phase: SetupPhase.REQUIRED } }),
        });
      }),
    );

    await eventually(() => expect(mainHeading()).toBe("A setup link is needed"));
    expect(pageText()).toContain("konfidence superadmin invite");
  });
});
