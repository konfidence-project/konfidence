<script lang="ts">
    import { BaseEdge, getBezierPath } from "@xyflow/svelte";
    import type { EdgeProps } from "@xyflow/svelte";

    let {
        id, sourceX, sourceY, sourcePosition, targetX, targetY, targetPosition,
        markerStart, markerEnd, interactionWidth, style, label, labelStyle,
    }: EdgeProps = $props();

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
</script>

<BaseEdge {id} {path} {markerStart} {markerEnd} {interactionWidth} {style}
    {label} {labelStyle} labelX={curve[1]} labelY={curve[2]} />
