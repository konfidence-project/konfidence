<script lang="ts">
    import "@ui5/webcomponents/dist/Icon.js";
    import "@ui5/webcomponents-icons/dist/accept.js";
    import "@ui5/webcomponents-icons/dist/arrow-right.js";
    import "@ui5/webcomponents-icons/dist/decline.js";
    import "@ui5/webcomponents-icons/dist/history.js";
    import "@ui5/webcomponents-icons/dist/media-pause.js";
    import "@ui5/webcomponents-icons/dist/question-mark.js";
    import "@ui5/webcomponents-icons/dist/redo.js";
    import "@ui5/webcomponents-icons/dist/synchronize.js";
    import { BaseEdge, getBezierPath } from "@xyflow/svelte";
    import type { Edge, EdgeProps } from "@xyflow/svelte";
    import { StatusBadge } from "@konfidence/design-system/components";
    import { statusIcon, statusLabel, statusTone } from "#lib/promotions/promotions.ts";
    import type { Promotion } from "#lib/promotions/promotions.ts";

    let {
        id, sourceX, sourceY, sourcePosition, targetX, targetY, targetPosition,
        data, selected, markerStart, markerEnd, interactionWidth,
    }: EdgeProps<Edge<{ promotion?: Promotion; stroke: string }>> = $props();

    // Stage targets use left-side handles. Keep the arrow on a short horizontal
    // approach, rather than letting a steep curve bend underneath its head.
    const ARROW_APPROACH = 16;
    const MAX_BEND_HEIGHT = 36;
    const END_CONTROL_SHARE = 0.3;
    const END_BEND_SHARE = 0.25;
    const STEEP_RATIO = 2;
    const curve = $derived(getBezierPath({
        sourcePosition,
        sourceX,
        sourceY,
        targetPosition,
        targetX: targetX - ARROW_APPROACH,
        targetY,
    }));
    // oxlint-disable-next-line eslint/max-statements -- Keep the continuous curve geometry in one calculation.
    const path = $derived.by(() => {
        const [defaultPath, centerX, centerY] = curve;
        const approachX = targetX - ARROW_APPROACH;
        const horizontalGap = approachX - sourceX;
        const verticalGap = targetY - sourceY;
        const finish = `L ${targetX},${targetY}`;
        if (horizontalGap <= 0 || Math.abs(verticalGap) <= horizontalGap * STEEP_RATIO) {
            return `${defaultPath} ${finish}`;
        }
        // A single tall cubic squeezes its turns into sharp elbows. Split at
        // the midpoint with matching tangents and bounded end bends instead.
        const bend = Math.sign(verticalGap) * Math.min(MAX_BEND_HEIGHT, Math.abs(verticalGap) * END_BEND_SHARE);
        const sourceControlX = sourceX + horizontalGap * END_CONTROL_SHARE;
        const targetControlX = approachX - horizontalGap * END_CONTROL_SHARE;
        return `M ${sourceX},${sourceY}
            C ${sourceControlX},${sourceY} ${sourceControlX},${sourceY + bend} ${centerX},${centerY}
            C ${targetControlX},${targetY - bend} ${targetControlX},${targetY} ${approachX},${targetY}
            ${finish}`;
    });
    const LABEL_WIDTH = 160;
    const LABEL_HEIGHT = 32;
    const EMPTY_LABEL_GAP = 4;
    const LABEL_APPROACH_SHARE = 0.5;
    const [, curveCenterX, labelY] = $derived(curve);
    // Include the final horizontal approach when centering the badge between cards.
    const labelX = $derived(curveCenterX + ARROW_APPROACH * LABEL_APPROACH_SHARE);
    const label = $derived(data?.promotion ? statusLabel(data.promotion) : "No promotions yet");
    const tone = $derived(data?.promotion ? statusTone(data.promotion) : "unknown");
    const stroke = $derived(data?.stroke ?? "var(--text-tertiary)");
</script>

{#if selected}
    <path d={path} fill="none" stroke="var(--border-focus)" stroke-width="8" stroke-opacity="0.25" aria-hidden="true" />
{/if}
<BaseEdge {id} {path} {markerStart} {markerEnd} {interactionWidth} style={`stroke: ${stroke}`} />
<foreignObject
    x={labelX - LABEL_WIDTH / 2}
    y={data?.promotion ? labelY - LABEL_HEIGHT / 2 : labelY - LABEL_HEIGHT - EMPTY_LABEL_GAP}
    width={LABEL_WIDTH}
    height={LABEL_HEIGHT}
    class="promotion-status-label"
    aria-hidden="true"
>
    <div class="flex h-full items-center justify-center">
        <!-- Status backgrounds can be translucent; mask the connection beneath the badge. -->
        <div class="rounded-[var(--badge-radius)] bg-surface-canvas">
            <StatusBadge status={tone} showDot={false} class={tone === "unknown" ? "bg-surface-canvas text-content-secondary" : undefined}>
                {#if data?.promotion}
                    <ui5-icon name={statusIcon(data.promotion)} class="size-3.5 shrink-0" style:color="inherit" aria-hidden="true"></ui5-icon>
                {/if}
                {label}
            </StatusBadge>
        </div>
    </div>
</foreignObject>

<style>
    .promotion-status-label {
        overflow: visible;
        pointer-events: all;
    }
</style>
