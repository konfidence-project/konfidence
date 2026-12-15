<script lang="ts">
    import { vectorRef } from "#lib/konfidence-api/vector-content.ts";
    import ArtifactsList from "#lib/vector-artifacts/ArtifactsList.svelte";
    import type { VectorDeploymentRow } from "./deployments.js";
    import VectorDeploymentFields from "./VectorDeploymentFields.svelte";

    interface Props {
        projectId: string;
        row: VectorDeploymentRow;
    }

    let { projectId, row }: Props = $props();
</script>

<div class="flex flex-col gap-5">
    <VectorDeploymentFields vectorDeployment={row.raw} />

    <section class="flex flex-col gap-2" aria-label="Landscape">
        <h3
            class="m-0 text-meta font-semibold uppercase tracking-[0.03em] text-content-tertiary"
        >
            Landscape
        </h3>
        <p class="m-0 flex flex-col gap-0.5 text-compact text-content-primary">
            <span class="[overflow-wrap:anywhere]">{row.landscape}</span>
            {#if row.landscape !== row.landscapeId}
                <span class="font-mono [overflow-wrap:anywhere] text-[color:var(--text-tertiary)]">{row.landscapeId}</span>
            {/if}
        </p>
    </section>

    <section class="flex flex-col gap-2" aria-label="Stage">
        <h3
            class="m-0 text-meta font-semibold uppercase tracking-[0.03em] text-content-tertiary"
        >
            Stage
        </h3>

        <p class="m-0 flex flex-col gap-0.5 text-compact text-content-primary">
            <span class="[overflow-wrap:anywhere]">{row.stageName}</span>
            {#if row.stageName !== row.stageId}
                <span class="font-mono [overflow-wrap:anywhere] text-[color:var(--text-tertiary)]">{row.stageId}</span>
            {/if}
        </p>
    </section>

    <ArtifactsList
        {projectId}
        landscapeId={row.landscapeId}
        vectorRef={vectorRef(row.raw.vector)}
        vectorDeploymentId={row.id}
        deployments={row.relatedArtifactDeployments}
    >
        {#snippet context()}<span class="font-mono">{row.id}</span>{/snippet}
    </ArtifactsList>
</div>
