<script lang="ts">
    import type { ComponentProps } from "svelte";
    import ArtifactsListContent from "./ArtifactsListContent.svelte";

    let props: ComponentProps<typeof ArtifactsListContent> = $props();
    const resourceKey = $derived(
        JSON.stringify([props.projectId, props.landscapeId, props.vectorRef, props.vectorDeploymentId ?? ""]),
    );
</script>

<!-- Queries switch their cache key in an effect, after the first render with new parameters.
     Remounting per resource keeps a previous version's artifacts from flashing up. -->
{#key resourceKey}
    <ArtifactsListContent {...props} />
{/key}
