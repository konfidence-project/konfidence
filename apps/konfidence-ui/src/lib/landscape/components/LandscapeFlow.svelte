<script lang="ts">
    /* oxlint-disable eslint/id-length -- SvelteFlow positions use x and y coordinates. */
    import "@xyflow/svelte/dist/style.css";
    import {
        Controls,
        MarkerType,
        PanOnScrollMode,
        Position,
        SvelteFlow,
    } from "@xyflow/svelte";
    import type { Edge, Node } from "@xyflow/svelte";
    import type { Landscape, Stage, VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
    import { buildLandscapeGraph, stageKey } from "#lib/landscape/landscapeGraph.ts";
    import { mode } from "mode-watcher";
    import LandscapeCanvasResize from "#lib/landscape/components/LandscapeCanvasResize.svelte";
    import LandscapeEmptyNode from "#lib/landscape/components/LandscapeEmptyNode.svelte";
    import PromotionEdge from "#lib/landscape/components/PromotionEdge.svelte";
    import StageNode from "#lib/landscape/components/StageNode.svelte";
    import { statusLabel, statusTone } from "#lib/promotions/promotions.ts";
    import type { StageOverlayReference } from "#lib/landscape/stageOverlay.svelte.ts";

    interface Props {
        landscapes: readonly Landscape[];
        stages: readonly Stage[];
        promotionConfigs: readonly VectorPromotionConfig[];
        selectedStage?: Stage;
        stageHref: (stage: Stage) => string;
        stageReference: (stage: Stage) => StageOverlayReference;
        selectedPromotionId?: string;
        highlightedStageKeys?: readonly string[];
        onPromotionSelect?: (promotionId: string, trigger: Element) => void;
        onPaneSelect?: () => void;
        onStageSelect?: (stage: Stage, trigger: HTMLElement) => void;
        suppressStageFocusReveal?: boolean;
        focusElement?: HTMLDivElement;
    }
    let {
        landscapes,
        stages,
        promotionConfigs,
        selectedStage,
        stageHref,
        stageReference,
        selectedPromotionId,
        highlightedStageKeys = [],
        onPromotionSelect,
        onPaneSelect,
        onStageSelect,
        suppressStageFocusReveal = false,
        focusElement = $bindable(),
    }: Props = $props();

    const nodeTypes = {
        "landscape-empty": LandscapeEmptyNode,
        stage: StageNode,
    };
    const edgeTypes = { promotion: PromotionEdge };
    // Cards have a fixed height with bounded vector previews; full references are on the details page.
    const CARD_WIDTH = 304;
    const CARD_HEIGHT = 256;
    const GAP = 24;
    // Columns are spaced like the former category columns, leaving room for the
    // dev(left)->prod(right) promotion edges drawn between them.
    const COLUMN_GAP = 176;
    const MIN_READABLE_ZOOM = 0.75;
    let canvasWidth = $state(0);

    const graph = $derived(
        buildLandscapeGraph(landscapes, stages, promotionConfigs),
    );
    const contentWidth = $derived(
        Math.max(1, graph.columnCount) * (CARD_WIDTH + COLUMN_GAP) - COLUMN_GAP,
    );
    const readableZoom = (width: number): number =>
        Math.max(
            MIN_READABLE_ZOOM,
            Math.min(1, (width - GAP - GAP) / contentWidth),
        );
    const defaults = {
        connectable: false,
        deletable: false,
        draggable: false,
        focusable: false,
        selectable: false,
    };

    const columnX = (column: number): number => column * (CARD_WIDTH + COLUMN_GAP);
    const rowY = (row: number): number => row * (CARD_HEIGHT + GAP);

    const nodes = $derived.by((): Node[] => {
        const stageNodes: Node[] = graph.stages.map((placement) => {
            const key = stageKey(placement.landscapeId, placement.stage.name);
            return {
                ...defaults,
                data: {
                    href: stageHref(placement.stage),
                    landscapeName: placement.landscapeName,
                    onSelect: onStageSelect,
                    reference: stageReference(placement.stage),
                    selected:
                        (placement.stage.id === selectedStage?.id &&
                            placement.stage.landscapeId === selectedStage.landscapeId) ||
                        highlightedStageKeys.includes(key),
                    stage: placement.stage,
                    suppressFocusReveal: suppressStageFocusReveal,
                },
                height: CARD_HEIGHT,
                id: key,
                position: { x: columnX(placement.column), y: rowY(placement.row) },
                sourcePosition: Position.Right,
                targetPosition: Position.Left,
                type: "stage",
                width: CARD_WIDTH,
            };
        });
        const emptyNodes: Node[] = graph.emptyLandscapes.map((placement) => ({
            ...defaults,
            data: { landscapeName: placement.landscapeName },
            height: CARD_HEIGHT,
            id: JSON.stringify(["landscape-empty", placement.landscapeId]),
            position: { x: columnX(placement.column), y: rowY(placement.row) },
            type: "landscape-empty",
            width: CARD_WIDTH,
        }));
        return [...stageNodes, ...emptyNodes];
    });

    const colorMode = $derived(mode.current === "dark" ? "dark" : "light");
    const edges = $derived.by((): Edge[] =>
        graph.edges.map((edge) => {
            const tone = edge.promotion ? statusTone(edge.promotion) : "unknown";
            const stroke = tone === "unknown" || tone === "neutral"
                ? "var(--text-tertiary)"
                : `var(--status-${tone}-fg)`;
            return {
                ariaLabel: edge.promotion
                    ? `View promotion details from ${edge.sourceName} to ${edge.targetName}: ${statusLabel(edge.promotion)}`
                    : `Promotion from ${edge.sourceName} to ${edge.targetName}: No promotions yet`,
                ariaRole: edge.promotion ? "button" : "img",
                class: ["landscape-promotion-edge", { "has-promotion": edge.promotion !== undefined }],
                data: { promotion: edge.promotion, stroke },
                domAttributes: {
                    onkeydown: edge.promotion ? (event: KeyboardEvent) => activateEdge(event, edge.id) : undefined,
                },
                focusable: edge.promotion !== undefined,
                id: edge.id,
                markerEnd: {
                    color: stroke,
                    height: 20,
                    markerUnits: "userSpaceOnUse",
                    type: MarkerType.ArrowClosed,
                    width: 20,
                },
                selectable: false,
                selected: edge.id === selectedPromotionId,
                source: edge.sourceStageKey,
                target: edge.targetStageKey,
                type: "promotion",
            };
        }),
    );

    const onEdgeClick = ({ edge, event }: { edge: Edge; event: MouseEvent }): void => {
        onPromotionSelect?.(edge.id, event.currentTarget as Element);
    };

    const activateEdge = (event: KeyboardEvent, promotionId: string): void => {
        if (event.key !== "Enter" && event.key !== " ") {
            return;
        }
        event.preventDefault();
        onPromotionSelect?.(promotionId, event.currentTarget as Element);
    };

</script>

<div
    bind:this={focusElement}
    bind:clientWidth={canvasWidth}
    tabindex="-1"
    class="h-full min-h-0 min-w-0 bg-surface-canvas [&_.svelte-flow]:[--xy-background-color:var(--surface-canvas)] [&_.svelte-flow]:[--xy-controls-button-background-color:var(--surface-default)] [&_.svelte-flow]:[--xy-controls-button-color:var(--text-primary)] [&_.svelte-flow]:[--xy-controls-button-border-color:var(--border-subtle)]"
    data-testid="landscape-flow"
>
    {#if canvasWidth > 0}
        <SvelteFlow
            {nodes}
            {nodeTypes}
            {edgeTypes}
            initialViewport={{
                x: GAP,
                y: GAP,
                zoom: readableZoom(canvasWidth),
            }}
            {edges}
            forceColorMode={colorMode}
            minZoom={0.1}
            maxZoom={1.5}
            nodesDraggable={false}
            nodesConnectable={false}
            nodesFocusable={false}
            elementsSelectable={false}
            selectionOnDrag={false}
            edgesFocusable={true}
            onedgeclick={onEdgeClick}
            onpaneclick={onPaneSelect}
            deleteKey={null}
            selectionKey={null}
            multiSelectionKey={null}
            panOnScroll
            panOnScrollMode={PanOnScrollMode.Free}
        >
            <Controls showLock={false} />
            <LandscapeCanvasResize
                {canvasWidth}
                {contentWidth}
                gap={GAP}
                minReadableZoom={MIN_READABLE_ZOOM}
            />
        </SvelteFlow>
    {/if}
</div>

<style>
    /* Keep the status colour when selected or focused; emphasize the path instead. */
    :global(.landscape-promotion-edge.has-promotion .svelte-flow__edge-interaction),
    :global(.landscape-promotion-edge.has-promotion .svelte-flow__edge-path),
    :global(.landscape-promotion-edge.has-promotion .promotion-status-label) {
        cursor: pointer;
    }

    :global(.landscape-promotion-edge .svelte-flow__edge-path) {
        stroke-width: 2;
    }

    :global(.landscape-promotion-edge.selected .svelte-flow__edge-path),
    :global(.landscape-promotion-edge:focus-visible .svelte-flow__edge-path) {
        stroke-width: 3.5;
    }

    :global(.landscape-promotion-edge:focus-visible .svelte-flow__edge-path) {
        filter: drop-shadow(0 0 2px var(--border-focus));
    }
</style>
