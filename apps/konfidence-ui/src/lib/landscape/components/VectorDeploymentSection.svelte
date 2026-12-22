<script lang="ts">
    import "@ui5/webcomponents/dist/Icon.js";
    import "@ui5/webcomponents-icons/dist/error.js";
    import "@ui5/webcomponents-icons/dist/question-mark.js";
    import { Button, EmptyState, OrbitLoader } from "@konfidence/design-system/components";
    import { HTTP_NOT_FOUND } from "#lib/http-status.ts";
    import { useVectorDeployment } from "#lib/queries.svelte.ts";
    import VectorDeploymentFields from "#lib/vector-deployments/VectorDeploymentFields.svelte";

    interface Props {
        projectId: string;
        landscapeId: string;
        /** Undefined when the stage version has none yet; shows the empty state without a request. */
        vectorDeploymentId: string | undefined;
    }
    let { projectId, landscapeId, vectorDeploymentId }: Props = $props();

    const query = useVectorDeployment(
        () => ({ landscapeId, projectId, vectorDeploymentId: vectorDeploymentId ?? "" }),
        { enabled: () => vectorDeploymentId !== undefined },
    );
    const notFound = $derived(query.error?.status === HTTP_NOT_FOUND);
</script>

{#snippet emptyDeployment()}
    <EmptyState
        tone="empty"
        title="No vector deployment"
        description="This stage version has no vector deployment."
    >
        {#snippet icon()}<ui5-icon name="question-mark" aria-hidden="true"></ui5-icon>{/snippet}
    </EmptyState>
{/snippet}

<!-- Disabled queries retain their previous data and error, so the selected version takes precedence. -->
{#if vectorDeploymentId === undefined}
    {@render emptyDeployment()}
{:else if query.loading}
    <OrbitLoader label="Loading vector deployment" />
{:else if query.error && !notFound}
    <EmptyState
        tone="error"
        title="Vector deployment could not be loaded"
        description={query.error.message}
    >
        {#snippet icon()}<ui5-icon name="error" aria-hidden="true"></ui5-icon>{/snippet}
        {#snippet action()}
            <Button variant="secondary" onclick={() => query.reload()}
                ><span>Retry</span></Button
            >
        {/snippet}
    </EmptyState>
{:else if notFound || !query.data}
    {@render emptyDeployment()}
{:else}
    <VectorDeploymentFields vectorDeployment={query.data} />
{/if}
