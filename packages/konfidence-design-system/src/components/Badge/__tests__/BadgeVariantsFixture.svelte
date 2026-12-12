<script lang="ts">
    import Badge from "../Badge.svelte";
    import type { TagColor } from "../../Tag/types.js";

    const colors: readonly TagColor[] = ["neutral", "red", "orange", "amber", "lime", "green", "teal", "cyan", "blue", "indigo", "violet", "pink", "slate"];
</script>

<div role="group" aria-label="Badge variants" class="grid w-[640px] gap-3 bg-surface-card p-4">
    {#each colors as color (color)}
        <div class="flex items-center gap-3">
            <span class="w-16 text-meta text-content-secondary capitalize">{color}</span>
            <Badge status="unknown" {color}>State</Badge>
            <Badge status="unknown" {color} variant="subtle">State</Badge>
            <Badge status="unknown" {color} size="md" showDot={false}>State</Badge>
            <Badge status="unknown" {color} size="md" variant="subtle" showDot={false}>State</Badge>
        </div>
    {/each}
    <div class="flex items-center gap-3">
        <Badge status="healthy">Healthy</Badge>
        <Badge status="rejected">Rejected</Badge>
        <Badge status="superseded" variant="subtle">Superseded</Badge>
        <Badge status="unknown">Unknown</Badge>
    </div>
</div>
