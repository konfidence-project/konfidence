<script lang="ts">
    import Tag from "../Tag.svelte";
    import type { TagColor } from "../types.js";

    const colors: readonly TagColor[] = ["neutral", "red", "orange", "amber", "lime", "green", "teal", "cyan", "blue", "indigo", "violet", "pink", "slate"];
</script>

<div role="group" aria-label="Tag state variants" class="grid w-[640px] gap-3 bg-surface-card p-4">
    {#each colors as color (color)}
        <div class="flex items-center gap-3">
            <span class="w-16 text-meta text-content-secondary capitalize">{color}</span>
            <Tag {color} shape="pill" variant="filled" size="md" showDot>State</Tag>
            <Tag {color} shape="pill" size="md" showDot>State</Tag>
            <Tag {color} shape="pill" variant="filled" size="lg">State</Tag>
            <Tag {color} shape="pill" size="lg">State</Tag>
        </div>
    {/each}
    <div class="flex items-center gap-3">
        <Tag status="healthy" shape="pill" variant="filled" size="md" showDot>Healthy</Tag>
        <Tag status="rejected" shape="pill" variant="filled" size="md" showDot>Rejected</Tag>
        <Tag status="superseded" shape="pill" size="md" showDot>Superseded</Tag>
        <Tag status="unknown" shape="pill" variant="filled" size="md" showDot>Unknown</Tag>
    </div>
</div>
