<script lang="ts">
    import type { Snippet } from "svelte";
    import type { HTMLAnchorAttributes, HTMLAttributes, HTMLButtonAttributes } from "svelte/elements";
    import type { TagColor, TagSize } from "./types.js";
    import { TAG_PALETTE_CLASSES } from "./palettes.js";
    import "@ui5/webcomponents/dist/Icon.js";
    import "@ui5/webcomponents-icons/dist/AllIcons.js";

    interface CommonProps {
        color?: TagColor;
        /** S = 20px, M = 24px (default), independent of density. */
        size?: TagSize;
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
    let { color = "neutral", size = "md", mono = false, icon, wrap = false, interactive = false, href, disabled = false, class: className, children, ...rest }: Props = $props();
    // Low-specificity layout defaults leave consumer utilities such as max-w-48 effective.
    const classes = $derived([
        "tag inline-flex items-center gap-[5px] box-border [:where(&)]:max-w-full rounded-[var(--tag-radius)] border text-meta font-medium leading-[var(--tag-line-height)] whitespace-nowrap no-underline align-middle text-tag-fg bg-tag-bg border-tag-bd [&_svg]:size-[var(--icon-xs)] [&_svg]:shrink-0 motion-reduce:transition-none",
        `tag--${color}`,
        `tag--${size}`,
        TAG_PALETTE_CLASSES[color],
        size === "sm"
            ? "min-h-[var(--tag-height-sm)] px-[var(--tag-px-sm)] py-[var(--tag-py-sm)]"
            : "min-h-[var(--tag-height-md)] px-[var(--tag-px-md)] py-[var(--tag-py-md)]",
        mono ? "tag--mono font-mono" : "font-sans",
        wrap && "tag--wrap",
        (interactive || href !== undefined) && [
            "tag--interactive cursor-pointer touch-manipulation transition-[background,border-color,box-shadow] duration-[var(--motion-fast)] ease-[cubic-bezier(var(--ease))] focus-visible:outline-hidden focus-visible:shadow-[var(--tag-focus)] disabled:opacity-[var(--disabled-opacity)] disabled:cursor-default disabled:shadow-none aria-disabled:opacity-[var(--disabled-opacity)] aria-disabled:cursor-default aria-disabled:shadow-none",
            "not-disabled:not-aria-disabled:hover:bg-[color-mix(in_srgb,var(--tag-fg)_10%,var(--tag-bg))] not-disabled:not-aria-disabled:hover:border-[color-mix(in_srgb,var(--tag-fg)_55%,var(--tag-bd))] not-disabled:not-aria-disabled:hover:filter-none not-disabled:not-aria-disabled:active:bg-[color-mix(in_srgb,var(--tag-fg)_16%,var(--tag-bg))]",
            color === "teal" || href !== undefined ? "[--tag-focus:var(--focus-ring-teal)]" : "[--tag-focus:var(--focus-ring)]",
        ],
        className,
    ]);
</script>
{#snippet content()}
    <!-- UI5's unlayered icon color must not override the inherited palette. -->
    {#if icon}<ui5-icon class="tag__icon size-[var(--icon-xs)] shrink-0 text-inherit!" name={icon} aria-hidden="true"></ui5-icon>{/if}
    <span class={["tag__label min-w-0", wrap && "whitespace-normal wrap-anywhere"]}>{@render children()}</span>
{/snippet}
{#if href !== undefined}
    <a {...rest as HTMLAnchorAttributes} class={classes} href={disabled ? undefined : href} aria-disabled={disabled ? "true" : undefined} onclick={disabled ? undefined : (rest as HTMLAnchorAttributes).onclick}>
        {@render content()}
    </a>
{:else if interactive}
    <button {...rest as HTMLButtonAttributes} class={classes} type={(rest as HTMLButtonAttributes).type ?? "button"} {disabled}>
        {@render content()}
    </button>
{:else}
    <span {...rest as HTMLAttributes<HTMLSpanElement>} class={classes}>
        {@render content()}
    </span>
{/if}
