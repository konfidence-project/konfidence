<script lang="ts">
    import Tag from "../Tag.svelte";
    import type { TagColor, TagShape, TagSize, TagVariant } from "../types.js";

    interface Props { label?: string; color?: TagColor; size?: TagSize; shape?: TagShape; variant?: TagVariant; status?: string; showDot?: boolean; animated?: boolean; mono?: boolean; icon?: string; interactive?: boolean; href?: string; disabled?: boolean; onclick?: () => void; class?: string; wrap?: boolean; }
    let { label = "Promotion", color, size = "sm", shape = "rounded", variant = "subtle", status, showDot = false, animated = false, mono = false, icon, interactive = false, href, disabled = false, onclick, class: className, wrap = false }: Props = $props();
</script>
{#if href !== undefined}
    <Tag {href} {disabled} {onclick} {color} {size} {shape} {variant} {status} {showDot} {animated} {mono} {icon} class={className} {wrap}>{label}</Tag>
{:else if interactive}
    <Tag interactive {disabled} {onclick} {color} {size} {shape} {variant} {status} {showDot} {animated} {mono} {icon} class={className} {wrap}>{label}</Tag>
{:else}
    <Tag {color} {size} {shape} {variant} {status} {showDot} {animated} {mono} {icon} class={className} {wrap}>{label}</Tag>
{/if}
