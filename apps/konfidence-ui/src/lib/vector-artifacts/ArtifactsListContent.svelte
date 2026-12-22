<script lang="ts">
    import "@ui5/webcomponents/dist/Icon.js";
    import "@ui5/webcomponents-icons/dist/error.js";
    import "@ui5/webcomponents-icons/dist/product.js";
    import type { Snippet } from "svelte";
    import { SvelteURLSearchParams } from "svelte/reactivity";
    import {
        Button,
        EmptyState,
        Link,
        OrbitLoader,
        StatusBadge,
    } from "@konfidence/design-system/components";
    import { resolve } from "$app/paths";
    import { page } from "$app/state";
    import { statusLabel } from "#lib/artifact-deployments/deployments.ts";
    import { LANDSCAPE_PARAM, VECTOR_DEPLOYMENT_PARAM } from "#lib/deployments/params.ts";
    import type { ArtifactDeployment } from "#lib/konfidence-api/types.ts";
    import { useArtifactDeployments, useVectorContent } from "#lib/queries.svelte.ts";
    import { EMBEDDED_ON, EMBEDDED_QUERY, isEmbedded } from "#lib/shell/embedded.ts";
    import { toArtifactRows } from "./artifacts.ts";

    interface Props {
        projectId: string;
        landscapeId: string;
        /** Vector ref whose content is the main list. */
        vectorRef: string;
        /** Current vector deployment. Without one, every artifact is shown as not deployed. */
        vectorDeploymentId?: string | undefined;
        /** Deployments already loaded for the vector deployment. When omitted, they are queried. */
        deployments?: readonly ArtifactDeployment[] | undefined;
        /** Line below the title naming what the list is for. */
        context: Snippet;
    }

    let { projectId, landscapeId, vectorRef, vectorDeploymentId, deployments, context }: Props =
        $props();
    const titleId = $props.id();

    const contentQuery = useVectorContent(() => ({ projectId, ref: vectorRef }));
    // Without a vector deployment there is nothing to query: an unfiltered request would return
    // the deployments of the whole landscape.
    const deploymentsQuery = useArtifactDeployments(
        () => ({ landscapeId, projectId, vectorDeploymentId }),
        { enabled: () => vectorDeploymentId !== undefined && deployments === undefined },
    );

    const components = $derived(contentQuery.data?.components);
    const contentLoading = $derived(!components && contentQuery.loading);
    const contentFailed = $derived(!components && !contentLoading);

    const knownDeployments = $derived(
        deployments ?? (vectorDeploymentId === undefined ? [] : deploymentsQuery.data),
    );
    const deploymentsLoading = $derived(!knownDeployments && deploymentsQuery.loading);
    const deploymentsFailed = $derived(!knownDeployments && !deploymentsLoading);

    const rows = $derived(
        toArtifactRows({ components, deployments: knownDeployments, vectorDeploymentId }),
    );
    const loading = $derived(contentLoading || (rows.length === 0 && deploymentsLoading));

    const artifactDeploymentsUrl = $derived.by(() => {
        if (vectorDeploymentId === undefined) {
            return undefined;
        }
        const params = new SvelteURLSearchParams([
            [VECTOR_DEPLOYMENT_PARAM, vectorDeploymentId],
            [LANDSCAPE_PARAM, landscapeId],
        ]);
        if (isEmbedded(page.url)) {
            params.set(EMBEDDED_QUERY, EMBEDDED_ON);
        }
        return `${resolve("/(shell)/projects/[projectId]/artifact-deployments", { projectId })}?${params}`;
    });

    const retryAll = () => {
        contentQuery.reload();
        deploymentsQuery.reload();
    };
</script>

{#snippet warning(message: string, retry: () => void)}
    <div role="alert" class="flex flex-wrap items-center gap-2 text-compact text-content-secondary">
        <p class="m-0">{message}</p>
        <Button variant="secondary" onclick={retry}><span>Retry</span></Button>
    </div>
{/snippet}

<section class="flex min-w-0 flex-col gap-3" aria-labelledby={titleId}>
    <header class="flex flex-col gap-1">
        <h3
            id={titleId}
            class="m-0 text-meta font-semibold uppercase tracking-[0.03em] text-content-tertiary"
        >
            {loading || (contentFailed && rows.length === 0) ? "Artifacts" : `Artifacts (${rows.length})`}
        </h3>
        <p class="m-0 text-compact text-content-secondary [overflow-wrap:anywhere]">
            {@render context()}
        </p>
    </header>

    {#if loading}
        <OrbitLoader label="Loading artifacts" />
    {:else if contentFailed && (deploymentsFailed || rows.length === 0)}
        <EmptyState
            tone="error"
            title="Artifacts could not be loaded"
            description={contentQuery.error?.message}
        >
            {#snippet icon()}<ui5-icon name="error" aria-hidden="true"></ui5-icon>{/snippet}
            {#snippet action()}
                <Button variant="secondary" onclick={retryAll}><span>Retry</span></Button>
            {/snippet}
        </EmptyState>
    {:else}
        {#if contentFailed}
            {@render warning("Vector content unavailable", contentQuery.reload)}
        {/if}
        {#if deploymentsFailed}
            {@render warning("Deployment status unavailable", deploymentsQuery.reload)}
        {/if}
        {#if rows.length === 0}
            <EmptyState tone="empty" title="No artifacts" description="This vector contains no artifacts.">
                {#snippet icon()}<ui5-icon name="product" aria-hidden="true"></ui5-icon>{/snippet}
            </EmptyState>
        {:else}
            {#if deploymentsLoading}
                <p class="sr-only" role="status">Loading deployment status</p>
            {/if}
            <ul class="m-0 flex list-none flex-col p-0" aria-label="Artifacts">
                {#each rows as row (`${row.name}\u0000${row.version}`)}
                    <li class="artifact-row">
                        <div class="flex min-w-0 flex-col gap-1">
                            <span class="text-compact font-semibold text-content-primary [overflow-wrap:anywhere]">{row.name}</span>
                            <span class="flex flex-wrap items-center gap-2 text-meta text-content-secondary">
                                <span class="font-mono [overflow-wrap:anywhere]">{row.version}</span>
                                {#if row.deployments.length > 1}
                                    <span>{row.deployments.length} deployments</span>
                                {/if}
                                {#if row.reused}
                                    <span class="rounded-[var(--tag-radius)] border border-[var(--tag-teal-bd)] bg-[var(--tag-teal-bg)] px-1.5 text-[var(--tag-teal-fg)]">Reused</span>
                                {/if}
                            </span>
                        </div>
                        {#if row.status}
                            <span title={row.rawStatus ? statusLabel(row.rawStatus) : undefined}>
                                <StatusBadge status={row.status.tone}>{row.status.label}</StatusBadge>
                            </span>
                        {:else if deploymentsLoading}
                            <span class="status-placeholder" aria-hidden="true"></span>
                        {/if}
                    </li>
                {/each}
            </ul>
        {/if}
    {/if}

    {#if artifactDeploymentsUrl && !loading}
        <p class="m-0 text-compact">
            <Link href={artifactDeploymentsUrl}>View in Artifact Deployments</Link>
        </p>
    {/if}
</section>

<style>
    .artifact-row {
        display: grid;
        grid-template-columns: minmax(0, 1fr) auto;
        gap: var(--space-2);
        align-items: center;
        padding: var(--space-3) 0;
        border-bottom: 1px solid var(--border-subtle);
    }

    .artifact-row:last-child {
        border-bottom: 0;
    }

    .status-placeholder {
        display: block;
        width: 5rem;
        height: 1.25rem;
        border-radius: var(--badge-radius);
        background: var(--surface-sunken);
    }
</style>
