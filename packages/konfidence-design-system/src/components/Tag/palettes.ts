import type { TagColor } from "./types.js";

// Tags and subtle badges share the same token-backed foreground, surface and border.
const TAG_PALETTE_CLASSES = {
  amber:
    "[--tag-fg:var(--tag-amber-fg)] [--tag-bg:var(--tag-amber-bg)] [--tag-bd:var(--tag-amber-bd)]",
  blue: "[--tag-fg:var(--tag-blue-fg)] [--tag-bg:var(--tag-blue-bg)] [--tag-bd:var(--tag-blue-bd)]",
  cyan: "[--tag-fg:var(--tag-cyan-fg)] [--tag-bg:var(--tag-cyan-bg)] [--tag-bd:var(--tag-cyan-bd)]",
  green:
    "[--tag-fg:var(--tag-green-fg)] [--tag-bg:var(--tag-green-bg)] [--tag-bd:var(--tag-green-bd)]",
  indigo:
    "[--tag-fg:var(--tag-indigo-fg)] [--tag-bg:var(--tag-indigo-bg)] [--tag-bd:var(--tag-indigo-bd)]",
  lime: "[--tag-fg:var(--tag-lime-fg)] [--tag-bg:var(--tag-lime-bg)] [--tag-bd:var(--tag-lime-bd)]",
  neutral:
    "[--tag-fg:var(--text-secondary)] [--tag-bg:var(--surface-sunken)] [--tag-bd:var(--border-subtle)]",
  orange:
    "[--tag-fg:var(--tag-orange-fg)] [--tag-bg:var(--tag-orange-bg)] [--tag-bd:var(--tag-orange-bd)]",
  pink: "[--tag-fg:var(--tag-pink-fg)] [--tag-bg:var(--tag-pink-bg)] [--tag-bd:var(--tag-pink-bd)]",
  red: "[--tag-fg:var(--tag-red-fg)] [--tag-bg:var(--tag-red-bg)] [--tag-bd:var(--tag-red-bd)]",
  slate:
    "[--tag-fg:var(--tag-slate-fg)] [--tag-bg:var(--tag-slate-bg)] [--tag-bd:var(--tag-slate-bd)]",
  teal: "[--tag-fg:var(--tag-teal-fg)] [--tag-bg:var(--tag-teal-bg)] [--tag-bd:var(--tag-teal-bd)]",
  violet:
    "[--tag-fg:var(--tag-violet-fg)] [--tag-bg:var(--tag-violet-bg)] [--tag-bd:var(--tag-violet-bd)]",
} satisfies Record<TagColor, string>;

export { TAG_PALETTE_CLASSES };
