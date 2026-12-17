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
import { afterEach, describe, expect, it } from "vitest";
import { App } from "./App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// The core answers a closed setup with not_found and an ErrorInfo that names SETUP_CLOSED
// (setup spec §6, public API spec §10). The detail is encoded by hand, because kden-api
// carries no schema for google.rpc.ErrorInfo.
function setupClosed(): ConnectError {
  const err = new ConnectError("setup: a superadmin exists", Code.NotFound);
  const errorInfo = new BinaryWriter()
    .tag(1, WireType.LengthDelimited)
    .string(SetupErrorReason[SetupErrorReason.SETUP_CLOSED])
    .tag(2, WireType.LengthDelimited)
    .string("konfidence.cloud")
    .finish();
  err.details.push({ type: "google.rpc.ErrorInfo", value: errorInfo });
  return err;
}

function installationBeforeSetup(): Transport {
  return createRouterTransport(({ service }) => {
    service(SetupService, {
      getSetupState: () => ({ setupState: { phase: SetupPhase.REQUIRED } }),
    });
  });
}

function installationAfterSetup(): Transport {
  return createRouterTransport(({ service }) => {
    service(SetupService, {
      getSetupState: () => {
        throw setupClosed();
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

describe("the start page", () => {
  afterEach(() => {
    act(() => root?.unmount());
    root = undefined;
    document.body.innerHTML = "";
  });

  it("shows the product name once the installation is set up", async () => {
    open("/", installationAfterSetup());

    await eventually(() => expect(mainHeading()).toBe("Konfidence"));
  });

  it("leads a person who opens / before the setup to /setup", async () => {
    const history = open("/", installationBeforeSetup());

    await eventually(() => expect(history.location.pathname).toBe("/setup"));
  });
});
