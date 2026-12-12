import { commands } from "vitest/browser";
import { beforeEach } from "vitest";
import type { Page } from "playwright";

declare module "vitest/browser" {
  interface BrowserCommands {
    emulateMedia: (options: Parameters<Page["emulateMedia"]>[0]) => Promise<void>;
    resetPointer: () => Promise<void>;
  }
}

beforeEach(async () => {
  // Vitest reuses browser pages, including pointer and media state, between tests.
  await Promise.all([
    commands.resetPointer(),
    commands.emulateMedia({ forcedColors: "none", reducedMotion: "no-preference" }),
  ]);
});
