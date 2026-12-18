<script lang="ts">
    import "@ui5/webcomponents/dist/Icon.js";
    import "@ui5/webcomponents-icons/dist/error.js";
    import "@ui5/webcomponents-icons/dist/question-mark.js";
    import "@ui5/webcomponents-icons/dist/history.js";
    import {
        Button,
        EmptyState,
        OrbitLoader,
        TabPanel,
    } from "@konfidence/design-system/components";
    import type { Stage } from "#lib/konfidence-api/types.ts";
    import StageVersionDetails from "#lib/landscape/components/StageVersionDetails.svelte";
    import VectorDeploymentSection from "#lib/landscape/components/VectorDeploymentSection.svelte";
    import type { StageView } from "#lib/landscape/stage-view.svelte.ts";
    import ArtifactsList from "#lib/vector-artifacts/ArtifactsList.svelte";

    interface Props {
        error?: string;
        errorStatus?: number;
        projectId: string;
        stage?: Stage;
        /** Selected version and tab, shared with the StageDetailsControls rendered by the owner. */
        view: StageView;
        status: "loading" | "ready" | "error";
        onRetry: () => void;
    }
    let {
        error,
        errorStatus,
        projectId,
        stage,
        view,
        status,
        onRetry,
    }: Props = $props();

    const roleLabel = $derived(view.role === "active" ? "Active" : "Target");
</script>

{#if status === "loading"}
    <OrbitLoader label="Loading stage details" />
{:else if status === "error" && errorStatus === 403}
    <EmptyState
        tone="error"
        title="Stage access denied"
        description="You do not have permission to view this stage."
    >
        {#snippet icon()}<ui5-icon name="error" aria-hidden="true"></ui5-icon>{/snippet}
    </EmptyState>
{:else if status === "error" && errorStatus !== 404}
    <EmptyState
        tone="error"
        title="Stage details could not be loaded"
        description={error}
    >
        {#snippet icon()}<ui5-icon name="error" aria-hidden="true"></ui5-icon>{/snippet}
        {#snippet action()}
            <Button variant="secondary" onclick={onRetry}><span>Retry</span
                ></Button>
        {/snippet}
    </EmptyState>
{:else if !stage || status === "error"}
    <EmptyState
        tone="empty"
        title="Stage not found"
        description="The requested stage is not available in this project."
    >
        {#snippet icon()}<ui5-icon name="question-mark" aria-hidden="true"
            ></ui5-icon>{/snippet}
    </EmptyState>
{:else if !view.version}
    <EmptyState
        tone="empty"
        title="No stage versions yet"
        description="This stage has neither a target nor an active version."
    >
        {#snippet icon()}<ui5-icon name="history" aria-hidden="true"></ui5-icon>{/snippet}
    </EmptyState>
{:else}
    {@const version = view.version}
    <TabPanel tabs={view.tabs} value="overview">
        <StageVersionDetails label={roleLabel} {version} />
    </TabPanel>
    <TabPanel tabs={view.tabs} value="vector">
        <VectorDeploymentSection
            {projectId}
            landscapeId={stage.landscapeId}
            vectorDeploymentId={version.vectorDeploymentId ?? undefined}
        />
    </TabPanel>
    <TabPanel tabs={view.tabs} value="artifacts">
        <ArtifactsList
            {projectId}
            landscapeId={stage.landscapeId}
            vectorRef={version.vector}
            vectorDeploymentId={version.vectorDeploymentId ?? undefined}
        >
            {#snippet context()}Deployments for {roleLabel} version · <span
                    class="font-mono">{version.id}</span
                >{/snippet}
        </ArtifactsList>
    </TabPanel>
{/if}
