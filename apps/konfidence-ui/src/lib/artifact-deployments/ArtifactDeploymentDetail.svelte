<script lang="ts">
    import { Tag } from "@konfidence/design-system/components";
    import type { ArtifactDeploymentRow } from "./deployments.js";
    import { statusLabel, statusTone } from "./deployments.js";

    interface Props {
        row: ArtifactDeploymentRow;
    }

    let { row }: Props = $props();
</script>

<div class="flex flex-col gap-5">
    <section class="flex flex-col gap-2" aria-label="Artifact">
        <h3
            class="m-0 text-meta font-semibold uppercase tracking-[0.03em] text-content-tertiary"
        >
            Artifact
        </h3>
        <dl class="m-0 grid min-w-0 grid-cols-[minmax(0,8rem)_minmax(0,1fr)] gap-x-3 gap-y-2 text-compact">
            <dt class="text-content-tertiary">Component</dt>
            <dd class="m-0 min-w-0 [overflow-wrap:anywhere] text-content-primary">{row.component}</dd>
            <dt class="text-content-tertiary">Version</dt>
            <dd class="m-0 min-w-0 font-mono [overflow-wrap:anywhere] text-content-primary">
                {row.version}
            </dd>
            <dt class="text-content-tertiary">Repository</dt>
            <dd class="m-0 min-w-0 font-mono [overflow-wrap:anywhere] text-content-primary">
                {row.repository}
            </dd>
            <dt class="text-content-tertiary">Status</dt>
            <dd class="m-0 min-w-0 text-content-primary">
                <Tag status={statusTone(row.status)} shape="pill" variant="filled" size="md" showDot>{statusLabel(row.status)}</Tag>
            </dd>
            <dt class="text-content-tertiary">Deployment id</dt>
            <dd
                class="m-0 min-w-0 font-mono [overflow-wrap:anywhere] text-content-primary"
                data-testid="artifact-detail-id"
            >
                {row.id}
            </dd>
        </dl>
    </section>

    <section class="flex flex-col gap-2" aria-label="Landscape">
        <h3
            class="m-0 text-meta font-semibold uppercase tracking-[0.03em] text-content-tertiary"
        >
            Landscape
        </h3>
        <p class="m-0 flex flex-col gap-0.5 text-compact text-content-primary">
            <span class="[overflow-wrap:anywhere]">{row.landscape}</span>
            {#if row.landscape !== row.landscapeId}
                <span class="font-mono [overflow-wrap:anywhere] text-content-tertiary">{row.landscapeId}</span>
            {/if}
        </p>
    </section>

    <section class="flex flex-col gap-2" aria-label="Stages">
        <h3
            class="m-0 text-meta font-semibold uppercase tracking-[0.03em] text-content-tertiary"
        >
            Stages ({row.stageNames.length})
        </h3>
        {#if row.stageNames.length === 0}
            <p class="m-0 text-compact text-content-tertiary">
                No stages linked.
            </p>
        {:else}
            <ul class="m-0 flex flex-col gap-2 p-0 list-none" data-testid="artifact-detail-stages">
                {#each row.stageNames as name, index (row.stageIds[index] ?? name)}
                    <li
                        class="rounded-base border border-outline-subtle bg-surface-subtle px-3 py-2"
                    >
                        <div class="flex flex-col items-start gap-1">
                            <span class="[overflow-wrap:anywhere]">{name}</span>
                            {#if name !== row.stageIds[index]}
                                <span class="font-mono [overflow-wrap:anywhere] text-content-tertiary"
                                    >{row.stageIds[index]}</span
                                >
                            {/if}
                        </div>
                    </li>
                {/each}
            </ul>
        {/if}
    </section>

    <section class="flex flex-col gap-2" aria-label="Vector deployments">
        <h3
            class="m-0 text-meta font-semibold uppercase tracking-[0.03em] text-content-tertiary"
        >
            Vector deployments ({row.vectorDeploymentIds.length})
        </h3>
        {#if row.vectorDeploymentIds.length === 0}
            <p class="m-0 text-compact text-content-tertiary">
                No vector deployments linked.
            </p>
        {:else}
            <ul class="m-0 flex flex-col gap-2 p-0 list-none" data-testid="artifact-detail-vectors">
                {#each row.vectorDeploymentIds as id, index (id)}
                    {@const related = row.relatedVectorDeployments.find((vector) => vector.id === id)}
                    <li
                        class="rounded-base border border-outline-subtle bg-surface-subtle px-3 py-2"
                    >
                        <div class="flex flex-col items-start gap-1">
                            <span class="font-mono [overflow-wrap:anywhere]">{id}</span>
                            {#if related}
                                <span class="[overflow-wrap:anywhere]"
                                    >{related.vector.componentName}@{related.vector.componentVersion}</span
                                >
                                <Tag status="deploying" shape="pill" variant="filled" size="md" showDot>{related.status}</Tag>
                            {:else if row.vectorDeploymentLabels[index] && row.vectorDeploymentLabels[index] !== id}
                                <span>{row.vectorDeploymentLabels[index]}</span>
                            {/if}
                        </div>
                    </li>
                {/each}
            </ul>
        {/if}
    </section>
</div>
