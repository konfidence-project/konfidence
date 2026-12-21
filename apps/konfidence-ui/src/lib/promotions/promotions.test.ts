import { describe, expect, it } from "vitest";
import type { Promotion } from "./promotions.ts";
import {
  canExecutePromotionAction,
  promotionReasonError,
  statusTone,
  toPromotionGroup,
} from "./promotions.ts";

const promotion = (changes: Partial<Promotion> = {}): Promotion => ({
  id: "candidate",
  source: { kind: "VectorTemplate", name: "release" },
  status: "Waiting",
  target: { kind: "Stage", landscape: "test", name: "app" },
  vector: "vector",
  ...changes,
});

describe("waiting promotions", () => {
  it("excludes recorded rejections from the count and shortcut but retains their history", () => {
    const rejected = promotion({
      id: "rejected",
      override: { reason: "No", setAt: "2026-12-04T09:00:00Z", setBy: "operator", type: "Reject" },
      sequence: 2,
    });
    const waiting = promotion({ sequence: 1 });
    const group = toPromotionGroup({
      id: "flow",
      promotions: [waiting, rejected],
      source: waiting.source,
      target: waiting.target,
    });
    expect(group.waiting).toBe(1);
    expect(group.latestWaiting?.id).toBe("candidate");
    expect(group.promotions.map(({ id }) => id)).toEqual(["rejected", "candidate"]);
  });
});

describe("promotion action eligibility", () => {
  const actions = ["approve", "revoke-approval", "reject", "bypassGates"] as const;
  it.each([
    ["Pending", [true, false, true, true]],
    ["Error", [true, false, true, true]],
    ["Satisfied", [false, true, true, true]],
    [undefined, [false, false, true, true]],
  ] as const)("supports the actions for approval gate %s", (state, expected) => {
    const candidate = promotion({
      gates: state ? [{ state, type: "explicit-approval.konfidence.cloud" }] : undefined,
    });
    expect(actions.map((action) => canExecutePromotionAction(candidate, action))).toEqual(expected);
  });
  it.each([
    "Ready",
    "InProgress",
    "Blocked",
    "Succeeded",
    "Superseded",
    "Rejected",
    undefined,
  ] as const)("disallows all actions for status %s", (status) => {
    expect(
      actions.map((action) => canExecutePromotionAction(promotion({ status }), action)),
    ).toEqual([false, false, false, false]);
  });
  it.each(["Reject", "BypassGates"] as const)("disallows all actions after override %s", (type) => {
    const candidate = promotion({
      override: { reason: "Decision", setAt: "2026-12-04T09:00:00Z", setBy: "operator", type },
    });
    expect(actions.map((action) => canExecutePromotionAction(candidate, action))).toEqual([
      false,
      false,
      false,
      false,
    ]);
  });
  it("ignores unrelated gates", () => {
    const candidate = promotion({ gates: [{ state: "Satisfied", type: "other" }] });
    expect(actions.map((action) => canExecutePromotionAction(candidate, action))).toEqual([
      false,
      false,
      true,
      true,
    ]);
  });
});

describe("promotion reason validation", () => {
  it.each(["", " \n\t "])("requires a nonblank reason", (reason) => {
    expect(promotionReasonError(reason)).toBe("Enter a reason.");
  });
  it.each(["Valid reason", "x".repeat(1024), "😀".repeat(256), ` ${"x".repeat(1024)}\n`])(
    "accepts trimmed reasons within the UTF-8 byte limit",
    (reason) => {
      expect(promotionReasonError(reason)).toBeUndefined();
    },
  );
  it.each(["x".repeat(1025), "😀".repeat(257)])(
    "rejects reasons exceeding the UTF-8 byte limit",
    (reason) => {
      expect(promotionReasonError(reason)).toBe("The reason must not exceed 1024 UTF-8 bytes.");
    },
  );
});

describe("promotion status tones", () => {
  it.each([
    ["Waiting", "queued"],
    ["Ready", "queued"],
    ["InProgress", "promoting"],
    ["Blocked", "error"],
    ["Succeeded", "healthy"],
    ["Rejected", "error"],
    ["Superseded", "neutral"],
    [undefined, "unknown"],
  ] as const)("renders %s as %s", (status, tone) => {
    expect(statusTone(promotion({ status }))).toBe(tone);
  });
});
