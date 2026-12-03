<script lang="ts">
    import type { Snippet } from "svelte";
    import type { HTMLAnchorAttributes, HTMLAttributes, HTMLButtonAttributes } from "svelte/elements";
    import type { TagColor, TagShape, TagSize, TagVariant } from "./types.js";
    import { TAG_PALETTES, TAG_STATUS_STYLES, UNSTYLED_TAG_CLASSES } from "./palettes.js";
    import "@ui5/webcomponents/dist/Icon.js";
    import "@ui5/webcomponents-icons/dist/AllIcons.js";

    interface CommonProps {
        color?: TagColor;
        /** Optional presentation state; an explicit color takes precedence. */
        status?: string;
        /** Shape changes only the corner radius. */
        shape?: TagShape;
        /** Light surface and border (default) or a filled state surface. */
        variant?: TagVariant;
        /** XS = 20px, S = 24px (default), M and L retain the former badge sizes. */
        size?: TagSize;
        /** Show a decorative leading dot. Defaults to false. */
        showDot?: boolean;
        /** Pulse the optional dot; respects reduced motion. */
        animated?: boolean;
        /** Use the meta/monospace typeface for IDs and hashes. */
        mono?: boolean;
        /** Optional SAP icon name; omit for a text-only tag. */
        icon?: string;
        /** Allow long labels to wrap. Single-line by default. */
        wrap?: boolean;
        class?: string;
        children: Snippet;
    }
    type StaticProps = CommonProps & { interactive?: false; href?: never; disabled?: never } & Omit<HTMLAttributes<HTMLSpanElement>, "class" | "children" | "onclick">;
    type ButtonProps = CommonProps & { interactive: true; href?: never } & Omit<HTMLButtonAttributes, "class" | "children">;
    type LinkProps = CommonProps & { href: string; interactive?: true; disabled?: boolean } & Omit<HTMLAnchorAttributes, "class" | "children" | "href">;
    type Props = StaticProps | ButtonProps | LinkProps;
    let { color, status, shape = "rounded", variant = "subtle", size = "sm", showDot = false, animated = false, mono = false, icon, wrap = false, interactive = false, href, disabled = false, class: className, children, ...rest }: Props = $props();
    const statusStyle = $derived(status !== undefined && Object.hasOwn(TAG_STATUS_STYLES, status) ? TAG_STATUS_STYLES[status] : undefined);
    const palette = $derived(color ?? statusStyle?.color ?? "neutral");
    const paletteStyle = $derived(color ? TAG_PALETTES[color] : statusStyle ?? (status === undefined ? TAG_PALETTES.neutral : undefined));
    const SIZE_CLASSES: Record<TagSize, string> = {
        lg: "px-[calc(var(--spacing)*3-1px)] py-[calc(var(--spacing)*1.5-1px)] text-compact font-semibold leading-normal gap-2",
        md: "px-[var(--badge-px)] py-[var(--badge-py)] text-meta font-semibold leading-[1.4] gap-1.5",
        sm: "min-h-[var(--tag-height-sm)] px-[var(--tag-px-sm)] py-[var(--tag-py-sm)] text-meta font-medium leading-[var(--tag-line-height)] gap-[5px]",
        xs: "min-h-[var(--tag-height-xs)] px-[var(--tag-px-xs)] py-[var(--tag-py-xs)] text-meta font-medium leading-[var(--tag-line-height)] gap-[5px]",
    };
    // Low-specificity layout defaults leave consumer utilities such as max-w-48 effective.
    const classes = $derived([
        "tag inline-flex items-center box-border [:where(&)]:max-w-full [:where(&)]:justify-center border whitespace-nowrap no-underline align-middle text-tag-fg bg-tag-bg border-tag-bd [&_svg]:size-[var(--icon-xs)] [&_svg]:shrink-0 motion-reduce:transition-none",
        `tag--${palette}`,
        `tag--${size}`,
        shape === "pill" ? "rounded-[var(--badge-radius)]" : "rounded-[var(--tag-radius)]",
        SIZE_CLASSES[size],
        variant === "subtle" ? paletteStyle?.subtle ?? TAG_PALETTES.neutral.subtle : paletteStyle?.filled ?? UNSTYLED_TAG_CLASSES,
        mono ? "tag--mono font-mono" : "font-sans",
        wrap && "tag--wrap",
        (interactive || href !== undefined) && [
            "tag--interactive cursor-pointer touch-manipulation transition-[background,border-color,box-shadow] duration-[var(--motion-fast)] ease-[cubic-bezier(var(--ease))] focus-visible:outline-hidden focus-visible:shadow-[var(--tag-focus)] disabled:opacity-[var(--disabled-opacity)] disabled:cursor-default disabled:shadow-none aria-disabled:opacity-[var(--disabled-opacity)] aria-disabled:cursor-default aria-disabled:shadow-none",
            "not-disabled:not-aria-disabled:hover:bg-[color-mix(in_srgb,var(--tag-fg)_10%,var(--tag-bg))] not-disabled:not-aria-disabled:hover:border-[color-mix(in_srgb,var(--tag-fg)_55%,var(--tag-bd))] not-disabled:not-aria-disabled:hover:filter-none not-disabled:not-aria-disabled:active:bg-[color-mix(in_srgb,var(--tag-fg)_16%,var(--tag-bg))]",
            palette === "teal" || href !== undefined ? "[--tag-focus:var(--focus-ring-teal)]" : "[--tag-focus:var(--focus-ring)]",
        ],
        className,
    ]);
</script>
{#snippet content()}
    {#if showDot}
        <span class={["dot tag__dot size-2 shrink-0 rounded-full", variant === "subtle" ? "bg-current" : paletteStyle?.dot, animated && "animate-tag-pulse motion-reduce:animate-none"]} aria-hidden="true"></span>
    {/if}
    <!-- UI5's unlayered icon color must not override the inherited palette. -->
    {#if icon}<ui5-icon class="tag__icon size-[var(--icon-xs)] shrink-0 text-inherit!" name={icon} aria-hidden="true"></ui5-icon>{/if}
    <span class={["tag__label min-w-0", wrap && "whitespace-normal wrap-anywhere"]}>{@render children()}</span>
{/snippet}
{#if href !== undefined}
    <a {...rest as HTMLAnchorAttributes} class={classes} data-color={palette} data-status={status} data-shape={shape} data-variant={variant} href={disabled ? undefined : href} aria-disabled={disabled ? "true" : undefined} onclick={disabled ? undefined : (rest as HTMLAnchorAttributes).onclick}>
        {@render content()}
    </a>
{:else if interactive}
    <button {...rest as HTMLButtonAttributes} class={classes} data-color={palette} data-status={status} data-shape={shape} data-variant={variant} type={(rest as HTMLButtonAttributes).type ?? "button"} {disabled}>
        {@render content()}
    </button>
{:else}
    <span {...rest as HTMLAttributes<HTMLSpanElement>} class={classes} data-color={palette} data-status={status} data-shape={shape} data-variant={variant}>
        {@render content()}
    </span>
{/if}
