<script lang="ts">
    import type { Snippet } from "svelte";
    import type { HTMLAttributes } from "svelte/elements";
    import type { TagColor } from "../Tag/types.js";
    import { TAG_PALETTE_CLASSES } from "../Tag/palettes.js";

    interface Props extends Omit<HTMLAttributes<HTMLSpanElement>, "children" | "class"> {
        /** Semantic state. Unknown values retain their label and inherit the surrounding tone. */
        status: string;
        /** Whether to show the leading state dot. Defaults to `true`. */
        showDot?: boolean;
        /** Pulse the optional dot for any state; respects reduced motion. */
        animated?: boolean;
        /** Filled state surface (default) or a subtle tinted surface and border. */
        variant?: "filled" | "subtle";
        /** Small (default) or medium with larger text and spacing. */
        size?: "sm" | "md";
        /** Optional category palette, independent of the state label. */
        color?: TagColor;
        /** Extra class names for layout tweaks. */
        class?: string;
        /**
         * Human-readable label. Required — a badge without visible text
         * violates the design-system auditability rule.
         */
        children: Snippet;
    }

    let { status, showDot = true, animated = false, variant = "filled", size = "sm", color, class: className, children, ...rest }: Props = $props();

    const FILLED_PALETTES = {
        amber: { badge: "text-status-warning-fg bg-status-warning-bg", dot: "bg-status-warning-solid" },
        blue: { badge: "text-status-deploying-fg bg-status-deploying-bg", dot: "bg-status-deploying-solid" },
        cyan: { badge: "text-badge-cyan-fg bg-badge-cyan-bg", dot: "bg-badge-cyan-solid" },
        green: { badge: "text-status-healthy-fg bg-status-healthy-bg", dot: "bg-status-healthy-solid" },
        indigo: { badge: "text-badge-indigo-fg bg-badge-indigo-bg", dot: "bg-badge-indigo-solid" },
        lime: { badge: "text-badge-lime-fg bg-badge-lime-bg", dot: "bg-badge-lime-solid" },
        neutral: { badge: "text-status-queued-fg bg-status-queued-bg", dot: "bg-status-queued-solid" },
        orange: { badge: "text-status-degraded-fg bg-status-degraded-bg", dot: "bg-status-degraded-solid" },
        pink: { badge: "text-badge-pink-fg bg-badge-pink-bg", dot: "bg-badge-pink-solid" },
        red: { badge: "text-status-error-fg bg-status-error-bg", dot: "bg-status-error-solid" },
        slate: { badge: "text-status-superseded-fg bg-status-superseded-bg", dot: "bg-status-superseded-solid" },
        teal: { badge: "text-badge-teal-fg bg-badge-teal-bg", dot: "bg-badge-teal-solid" },
        violet: { badge: "text-status-promoting-fg bg-status-promoting-bg", dot: "bg-status-promoting-solid" },
    } satisfies Record<TagColor, { badge: string; dot: string }>;

    const STATUS_STYLES: Partial<Record<string, { badge: string; dot: string; palette: TagColor }>> = {
        active: { ...FILLED_PALETTES.blue, palette: "blue" },
        blocked: { ...FILLED_PALETTES.amber, palette: "amber" },
        degraded: { ...FILLED_PALETTES.orange, palette: "orange" },
        deploying: { ...FILLED_PALETTES.blue, palette: "blue" },
        error: { ...FILLED_PALETTES.red, palette: "red" },
        failed: { ...FILLED_PALETTES.red, palette: "red" },
        healthy: { ...FILLED_PALETTES.green, palette: "green" },
        promoting: { ...FILLED_PALETTES.violet, palette: "violet" },
        queued: { ...FILLED_PALETTES.neutral, palette: "neutral" },
        ready: { ...FILLED_PALETTES.violet, palette: "violet" },
        rejected: { badge: "text-status-rejected-fg bg-status-rejected-bg", dot: "bg-status-rejected-solid", palette: "red" },
        succeeded: { ...FILLED_PALETTES.green, palette: "green" },
        superseded: { ...FILLED_PALETTES.slate, palette: "slate" },
        waiting: { ...FILLED_PALETTES.neutral, palette: "neutral" },
        warning: { ...FILLED_PALETTES.amber, palette: "amber" },
    };
    const statusStyle = $derived(STATUS_STYLES[status]);
    const palette = $derived(color ?? statusStyle?.palette ?? "neutral");
    const filledStyle = $derived(color ? FILLED_PALETTES[color] : statusStyle);
</script>

<span class={[
    "badge inline-flex items-center whitespace-nowrap border font-semibold",
    size === "md"
        ? "badge--md gap-2 rounded-full text-compact leading-normal py-[calc(var(--spacing)*1.5-1px)] px-[calc(var(--spacing)*3-1px)]"
        : "gap-1.5 rounded-[var(--badge-radius)] pt-[var(--badge-py)] pb-[var(--badge-py)] pr-[var(--badge-px)] pl-2 text-meta leading-[1.4]",
    `badge--${status}`,
    variant === "subtle"
        ? [TAG_PALETTE_CLASSES[palette], "text-tag-fg bg-tag-bg border-tag-bd"]
        : ["border-transparent", filledStyle?.badge],
    animated && "badge--animated",
    variant === "subtle" && "badge--subtle",
    color && "badge--colored",
    className,
]} data-status={status} data-color={palette} {...rest}>
    {#if showDot}
        <span class={[
            "dot size-2 shrink-0 rounded-full",
            variant === "subtle" ? "bg-current" : filledStyle?.dot,
            animated && "animate-badge-pulse motion-reduce:animate-none",
        ]} aria-hidden="true"></span>
    {/if}
    {@render children()}
</span>
