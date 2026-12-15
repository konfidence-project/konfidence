import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, it } from "vitest";
import { App } from "./App";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

describe("the Konfidence UI", () => {
  afterEach(() => {
    document.body.innerHTML = "";
  });

  it("shows the product name when it opens", () => {
    const container = document.createElement("div");
    document.body.append(container);

    act(() => {
      createRoot(container).render(<App />);
    });

    expect(container.querySelector("h1")?.textContent).toBe("Konfidence");
  });
});
