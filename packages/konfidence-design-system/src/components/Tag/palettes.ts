import type { TagColor } from "./types.js";

interface PaletteStyles {
  subtle: string;
  filled: string;
  dot: string;
}

const TAG_PALETTES = {
  amber: {
    dot: "bg-status-warning-solid",
    filled:
      "[--tag-fg:var(--status-warning-fg)] [--tag-bg:var(--status-warning-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-amber-fg)] [--tag-bg:var(--tag-amber-bg)] [--tag-bd:var(--tag-amber-bd)]",
  },
  blue: {
    dot: "bg-status-deploying-solid",
    filled:
      "[--tag-fg:var(--status-deploying-fg)] [--tag-bg:var(--status-deploying-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-blue-fg)] [--tag-bg:var(--tag-blue-bg)] [--tag-bd:var(--tag-blue-bd)]",
  },
  cyan: {
    dot: "bg-badge-cyan-solid",
    filled:
      "[--tag-fg:var(--badge-cyan-fg)] [--tag-bg:var(--badge-cyan-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-cyan-fg)] [--tag-bg:var(--tag-cyan-bg)] [--tag-bd:var(--tag-cyan-bd)]",
  },
  green: {
    dot: "bg-status-healthy-solid",
    filled:
      "[--tag-fg:var(--status-healthy-fg)] [--tag-bg:var(--status-healthy-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-green-fg)] [--tag-bg:var(--tag-green-bg)] [--tag-bd:var(--tag-green-bd)]",
  },
  indigo: {
    dot: "bg-badge-indigo-solid",
    filled:
      "[--tag-fg:var(--badge-indigo-fg)] [--tag-bg:var(--badge-indigo-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-indigo-fg)] [--tag-bg:var(--tag-indigo-bg)] [--tag-bd:var(--tag-indigo-bd)]",
  },
  lime: {
    dot: "bg-badge-lime-solid",
    filled:
      "[--tag-fg:var(--badge-lime-fg)] [--tag-bg:var(--badge-lime-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-lime-fg)] [--tag-bg:var(--tag-lime-bg)] [--tag-bd:var(--tag-lime-bd)]",
  },
  neutral: {
    dot: "bg-status-queued-solid",
    filled:
      "[--tag-fg:var(--status-queued-fg)] [--tag-bg:var(--status-queued-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--text-secondary)] [--tag-bg:var(--surface-sunken)] [--tag-bd:var(--border-subtle)]",
  },
  orange: {
    dot: "bg-status-degraded-solid",
    filled:
      "[--tag-fg:var(--status-degraded-fg)] [--tag-bg:var(--status-degraded-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-orange-fg)] [--tag-bg:var(--tag-orange-bg)] [--tag-bd:var(--tag-orange-bd)]",
  },
  pink: {
    dot: "bg-badge-pink-solid",
    filled:
      "[--tag-fg:var(--badge-pink-fg)] [--tag-bg:var(--badge-pink-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-pink-fg)] [--tag-bg:var(--tag-pink-bg)] [--tag-bd:var(--tag-pink-bd)]",
  },
  red: {
    dot: "bg-status-error-solid",
    filled:
      "[--tag-fg:var(--status-error-fg)] [--tag-bg:var(--status-error-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-red-fg)] [--tag-bg:var(--tag-red-bg)] [--tag-bd:var(--tag-red-bd)]",
  },
  slate: {
    dot: "bg-status-superseded-solid",
    filled:
      "[--tag-fg:var(--status-superseded-fg)] [--tag-bg:var(--status-superseded-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-slate-fg)] [--tag-bg:var(--tag-slate-bg)] [--tag-bd:var(--tag-slate-bd)]",
  },
  teal: {
    dot: "bg-badge-teal-solid",
    filled:
      "[--tag-fg:var(--badge-teal-fg)] [--tag-bg:var(--badge-teal-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-teal-fg)] [--tag-bg:var(--tag-teal-bg)] [--tag-bd:var(--tag-teal-bd)]",
  },
  violet: {
    dot: "bg-status-promoting-solid",
    filled:
      "[--tag-fg:var(--status-promoting-fg)] [--tag-bg:var(--status-promoting-bg)] [--tag-bd:transparent]",
    subtle:
      "[--tag-fg:var(--tag-violet-fg)] [--tag-bg:var(--tag-violet-bg)] [--tag-bd:var(--tag-violet-bd)]",
  },
} satisfies Record<TagColor, PaletteStyles>;

// The status selects presentation only; it never changes shape, size or interaction.
const TAG_STATUS_STYLES: Partial<Record<string, PaletteStyles & { color: TagColor }>> = {
  active: { ...TAG_PALETTES.blue, color: "blue" },
  blocked: { ...TAG_PALETTES.amber, color: "amber" },
  degraded: { ...TAG_PALETTES.orange, color: "orange" },
  deploying: { ...TAG_PALETTES.blue, color: "blue" },
  error: { ...TAG_PALETTES.red, color: "red" },
  failed: { ...TAG_PALETTES.red, color: "red" },
  healthy: { ...TAG_PALETTES.green, color: "green" },
  promoting: { ...TAG_PALETTES.violet, color: "violet" },
  queued: { ...TAG_PALETTES.neutral, color: "neutral" },
  ready: { ...TAG_PALETTES.violet, color: "violet" },
  rejected: {
    ...TAG_PALETTES.red,
    color: "red",
    dot: "bg-status-rejected-solid",
    filled:
      "[--tag-fg:var(--status-rejected-fg)] [--tag-bg:var(--status-rejected-bg)] [--tag-bd:transparent]",
  },
  succeeded: { ...TAG_PALETTES.green, color: "green" },
  superseded: { ...TAG_PALETTES.slate, color: "slate" },
  waiting: { ...TAG_PALETTES.neutral, color: "neutral" },
  warning: { ...TAG_PALETTES.amber, color: "amber" },
};

const UNSTYLED_TAG_CLASSES =
  "[--tag-fg:currentColor] [--tag-bg:transparent] [--tag-bd:transparent]";

export { TAG_PALETTES, TAG_STATUS_STYLES, UNSTYLED_TAG_CLASSES };
