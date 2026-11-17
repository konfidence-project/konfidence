<script lang="ts">
    import { Button, ChangeList, OrbitLoader } from "@konfidence/design-system/components";
    import { useVectorDiff } from "#lib/queries.svelte.ts";
    import type { VectorDiffReference } from "#lib/konfidence-api/vector-diff.ts";
    import { promotionChanges } from "./changes.ts";
    import ChangeValue from "./ChangeValue.svelte";

    let { reference }: { reference: VectorDiffReference } = $props();
    const query = useVectorDiff(() => reference);
    const changes = $derived(query.data ? promotionChanges(query.data) : undefined);
</script>

{#snippet artifactValue(value: string | boolean, item: { id: string; name: string }, side: "old" | "new")}
    {@const presentation = changes?.artifacts.values.get(item.id)?.[side]}
    {#if presentation}<ChangeValue {presentation} name={item.name} {side} />{:else}{value}{/if}
{/snippet}
{#snippet featureValue(value: string | boolean, item: { id: string; name: string }, side: "old" | "new")}
    {@const presentation = changes?.features.values.get(item.id)?.[side]}
    {#if presentation}<ChangeValue {presentation} name={item.name} {side} />{:else}{value}{/if}
{/snippet}

<p class="m-0 text-meta text-content-tertiary [overflow-wrap:anywhere]">{reference.left} → {reference.right}</p>
{#if query.loading && !changes}
    <OrbitLoader label="Loading vector changes" />
{:else if query.error}
    <p role="alert" class="m-0 text-compact text-content-secondary">{query.error.status === 403 ? "You do not have access to vector changes." : query.error.status === 404 ? "Vector content is not available for this comparison." : "Vector changes could not be loaded."}</p>
    <Button onclick={query.reload}>Retry changes</Button>
{/if}
{#if changes}
    <section aria-label="Artifact changes" class="flex min-w-0 flex-col gap-2">
        <h3 class="m-0 text-meta font-semibold uppercase tracking-wide text-content-tertiary">Artifact Changes</h3>
        <ChangeList items={changes.artifacts.items} ariaLabel="Artifact changes" emptyLabel="No artifact changes." renderValue={artifactValue} />
    </section>
    <section aria-label="Feature changes" class="flex min-w-0 flex-col gap-2">
        <h3 class="m-0 text-meta font-semibold uppercase tracking-wide text-content-tertiary">Feature Toggles</h3>
        <ChangeList items={changes.features.items} ariaLabel="Feature changes" emptyLabel="No feature changes." renderValue={featureValue} />
    </section>
{/if}
