<script lang="ts">
    import { StatusBadge } from "@konfidence/design-system/components";
    import { stageStatuses } from "#lib/landscape/stageStatus.ts";
    import type { StageVersion } from "#lib/konfidence-api/types.ts";

    interface Props {
        label: string;
        version: StageVersion;
    }
    let { label, version }: Props = $props();
    const titleId = $props.id();
</script>

<section class="flex min-w-0 flex-col gap-3" aria-labelledby={titleId}>
    <h3
        class="m-0 text-meta font-semibold uppercase tracking-[0.03em] text-content-tertiary"
        id={titleId}
    >
        {label} version
    </h3>
    <dl class="m-0 grid min-w-0 grid-cols-[minmax(0,8rem)_minmax(0,1fr)] gap-x-3 gap-y-2 text-compact">
        <dt class="text-content-tertiary">Version ID</dt>
        <dd class="m-0 min-w-0 font-mono [overflow-wrap:anywhere]">{version.id}</dd>
        <dt class="text-content-tertiary">Vector</dt>
        <dd class="m-0 min-w-0 font-mono [overflow-wrap:anywhere]">{version.vector}</dd>
        <dt class="text-content-tertiary">Generation</dt>
        <dd class="m-0 min-w-0 font-mono">{version.stageGeneration}</dd>
        <dt class="text-content-tertiary">Status</dt>
        <dd class="m-0 min-w-0">
            <StatusBadge status={stageStatuses[version.status].badge}
                >{stageStatuses[version.status].label}</StatusBadge
            >
        </dd>
    </dl>
</section>
