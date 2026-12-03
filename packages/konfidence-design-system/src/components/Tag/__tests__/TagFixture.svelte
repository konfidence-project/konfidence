<script lang="ts">
    import Tag from "../Tag.svelte";
    import type { TagColor, TagSize } from "../types.js";

    interface Props { label?: string; color?: TagColor; size?: TagSize; mono?: boolean; icon?: string; interactive?: boolean; href?: string; disabled?: boolean; onclick?: () => void; class?: string; wrap?: boolean; }
    let { label = "Promotion", color = "teal", size = "md", mono = false, icon, interactive = false, href, disabled = false, onclick, class: className, wrap = false }: Props = $props();
</script>
{#if href !== undefined}
    <Tag {href} {disabled} {onclick} {color} {size} {mono} {icon} class={className} {wrap}>{label}</Tag>
{:else if interactive}
    <Tag interactive {disabled} {onclick} {color} {size} {mono} {icon} class={className} {wrap}>{label}</Tag>
{:else}
    <Tag {color} {size} {mono} {icon} class={className} {wrap}>{label}</Tag>
{/if}
