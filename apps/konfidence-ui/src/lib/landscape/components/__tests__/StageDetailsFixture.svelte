<script lang="ts">
    import type { ComponentProps } from "svelte";
    import StageDetails from "../StageDetails.svelte";
    import StageDetailsControls from "../StageDetailsControls.svelte";
    import { StageView } from "#lib/landscape/stage-view.svelte.ts";

    let props: Omit<ComponentProps<typeof StageDetails>, "view"> = $props();
    const view = new StageView(
        () => props.stage?.id,
        () => props.stage,
    );
</script>

{#if props.status === "ready" && props.stage && view.version}
    <StageDetailsControls stage={props.stage} {view} />
{/if}
<StageDetails {...props} {view} />
