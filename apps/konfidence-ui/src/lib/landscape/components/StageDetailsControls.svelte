<script lang="ts">
    import { Tabs } from "@konfidence/design-system/components";
    import type { Stage } from "#lib/konfidence-api/types.ts";
    import StageVersionSelector from "#lib/landscape/components/StageVersionSelector.svelte";
    import { STAGE_TABS } from "#lib/landscape/stage-view.svelte.ts";
    import type { StageView } from "#lib/landscape/stage-view.svelte.ts";

    // The panel renders these controls in its fixed toolbar, the full page above StageDetails.
    interface Props {
        stage: Stage;
        /** The view also passed to the StageDetails these controls belong to. */
        view: StageView;
        class?: string;
    }

    let { stage, view, class: className }: Props = $props();
</script>

<div class={["flex min-w-0 flex-col gap-3", className]}>
    <StageVersionSelector {stage} {view} />
    <Tabs tabs={view.tabs} ariaLabel="Stage details" items={STAGE_TABS} />
</div>
