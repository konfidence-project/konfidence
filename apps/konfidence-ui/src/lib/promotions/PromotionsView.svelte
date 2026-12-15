<script lang="ts">
    import { Button, EmptyState, ExpandableGroup, Link, OrbitLoader, PageHeader, SearchInput, Select, SidePanel } from "@konfidence/design-system/components";
    import type { Landscape, VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
    import { canChangePromotion, isApprovalPending, referenceLabel } from "./promotions.ts";
    import type { Promotion } from "./promotions.ts";
    import { compatibleOptions, filterPromotionGroups } from "./filters.ts";
    import type { PromotionUrlFilters } from "./filters.ts";
    import { usePromotionFilters } from "./usePromotionFilters.svelte.ts";
    import PromotionRow from "./PromotionRow.svelte";
    import { vectorLabel } from "./vector-label.ts";
    import PromotionDetail from "./PromotionDetail.svelte";
    import PromotionActions from "./PromotionActions.svelte";
    import PromotionActionFeedback from "./PromotionActionFeedback.svelte";
    import { panelDimensions } from "#lib/shell/panelDimensions.svelte.ts";
    import { createDesktopPanelViewport } from "#lib/shell/panelPresentation.svelte.ts";
    import { outsidePanelDismiss } from "#lib/shell/panel-outside-dismiss.ts";

    interface Props {
        projectId: string;
        urlFilters: PromotionUrlFilters;
        configs?: readonly VectorPromotionConfig[];
        landscapes?: readonly Landscape[];
        loading?: boolean;
        hasLoaded?: boolean;
        error?: string;
        onRetry: () => void;
    }
    let { projectId, urlFilters, configs = [], landscapes = [], loading = false, hasLoaded = false, error, onRetry }: Props = $props();
    let expanded = $state<Record<string, boolean>>({});
    const filters = usePromotionFilters(() => urlFilters);
    const groups = $derived(filterPromotionGroups(configs, landscapes, filters.values));
    const options = $derived(compatibleOptions(configs, landscapes, filters.values));
    const labelClass = "text-meta font-semibold uppercase tracking-[0.03em] text-content-tertiary";
    const selectedGroup = $derived(groups.find((group) => group.promotions.some((promotion) => promotion.id === filters.selectedId)));
    const selected = $derived(selectedGroup?.promotions.find((promotion) => promotion.id === filters.selectedId));
    // Do not close and re-enter the panel between a filter edit and a newer URL commit.
    const panelOpen = $derived(selected !== undefined || (filters.selectedId !== undefined && filters.selectionPending));
    const desktop = createDesktopPanelViewport();
    let feedbackTarget = $state<HTMLElement>();
    let panelCloseFocus = $state<HTMLButtonElement>();
    const decisionFocus = (promotion: Promotion): HTMLElement | undefined => {
        const config = configs.find((item) => item.promotions.some(({ id }) => id === promotion.id));
        return [
            panelCloseFocus,
            document.getElementById(`promotion-row-${promotion.id}`),
            config ? document.getElementById(`promotion-group-${config.id}`) : undefined,
            document.getElementById("promotions-view-title"),
        ].find((element) => element?.isConnected && element.getClientRects().length && !element.matches(":disabled")) ?? undefined;
    };
    let revealedId: string | undefined = undefined;
    let lastSelectedId: string | undefined = undefined;
    let lastConfigId: string | undefined = undefined;
    let wasOpen = false;
    let restoreFocus = false;
    let panelFocusKey = $state<string>();

    const closePanel = (): void => { restoreFocus = true; filters.close(); };
    const restoreRowFocus = (): void => {
        if (!restoreFocus) {return;}
        restoreFocus = false;
        queueMicrotask(() => {
            const row = document.getElementById(`promotion-row-${lastSelectedId}`);
            const group = document.getElementById(`promotion-group-${lastConfigId}`);
            const target = row?.getClientRects().length ? row : group ?? document.getElementById("promotions-view-title");
            if (target) { if (!(target instanceof HTMLButtonElement)) {target.tabIndex = -1;} target.focus({ preventScroll: true }); }
        });
    };

    $effect(() => {
        const id = filters.selectedId;
        const group = selectedGroup;
        if (id && hasLoaded && !group) {filters.clearSelection(id);}
        if (id && group && id !== revealedId) {
            expanded[group.config.id] = true;
            revealedId = id;
        } else if (!id) {revealedId = undefined;}
    });

    $effect.pre(() => {
        if (selected) {
            // Keep panel entry, but do not refocus a pending change after the user resumes work outside.
            if (!wasOpen || document.activeElement?.closest("[data-panel-surface]")) {panelFocusKey = selected.id;}
            lastSelectedId = selected.id;
            lastConfigId = selectedGroup?.config.id;
        } else if (wasOpen && !panelOpen && document.activeElement?.closest("[data-panel-surface]")) {restoreFocus = true;}
        wasOpen = panelOpen;
    });

    $effect(() => {
        if (!panelOpen) {restoreRowFocus();}
    });
</script>

<section use:outsidePanelDismiss={{ dismiss: filters.close, enabled: () => selected !== undefined && desktop.current, ignoreSelector: "[data-promotion-group], [data-promotion-filters], [data-promotion-refresh], [data-promotion-feedback]" }}
    class="mx-auto flex w-full max-w-[84rem] flex-col gap-5 px-6 pt-6 pb-10" aria-labelledby="promotions-view-title">
    <PageHeader id="promotions-view-title" title="Promotions" />
    <PromotionActionFeedback portalTarget={panelOpen && !desktop.current ? feedbackTarget : undefined} fallbackFocus={decisionFocus} />
    {#if hasLoaded}
        {#if error}
            <div data-promotion-refresh role="alert" class="flex flex-wrap items-center gap-3 rounded-[var(--card-radius)] border border-outline-subtle bg-status-error-bg p-3 text-compact text-status-error-fg">
                <span>Could not refresh promotions. Showing previously loaded data. {error}</span>
                <Button variant="secondary" onclick={onRetry}>Retry</Button>
            </div>
        {/if}
        <div data-promotion-filters class="flex flex-wrap items-end gap-3 rounded-[var(--card-radius)] border border-outline-subtle bg-surface-subtle px-4 py-3">
            <label class="flex min-w-0 grow basis-64 flex-col gap-1">
                <span class={labelClass}>Search</span>
                <SearchInput bind:value={filters.query} aria-label="Search promotions" placeholder="Search configuration, promotion, vector, approval…" class="w-full max-w-none" />
            </label>
            <label class="flex min-w-0 grow basis-48 flex-col gap-1">
                <span class={labelClass}>Landscape</span>
                <Select aria-label="Filter by landscape" value={filters.values.landscape} onchange={(event) => filters.change("landscapeId", event.currentTarget.value)}>
                    <option value="">All landscapes</option>
                    {#each options.landscapes as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
                </Select>
            </label>
            <label class="flex min-w-0 grow basis-48 flex-col gap-1">
                <span class={labelClass}>Stage</span>
                <Select aria-label="Filter by stage" value={filters.values.stage} onchange={(event) => filters.change("promotionStage", event.currentTarget.value)}>
                    <option value="">All stages</option>
                    {#each options.stages as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
                </Select>
            </label>
            <label class="flex min-w-0 grow basis-48 flex-col gap-1">
                <span class={labelClass}>PromotionConfig</span>
                <Select aria-label="Filter by promotion configuration" value={filters.values.config} onchange={(event) => filters.change("promotionConfig", event.currentTarget.value)}>
                    <option value="">All configurations</option>
                    {#each options.configs as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
                </Select>
            </label>
            <div class="flex min-w-0 flex-col">
                <span class={labelClass} aria-hidden="true">&nbsp;</span>
                <div class="flex items-center border border-transparent px-1.5 py-2 text-compact leading-[1.4]">
                    <Link onclick={filters.clear} disabled={!filters.active}
                        class={!filters.active ? "invisible pointer-events-none" : undefined}
                        aria-hidden={!filters.active} tabindex={filters.active ? 0 : -1}
                        data-testid="promotion-view-clear-filters">Clear filters</Link>
                </div>
            </div>
        </div>
    {/if}
    {#if !hasLoaded && loading}
        <div class="flex justify-center py-12"><OrbitLoader label="Loading promotions…" /></div>
    {:else if error && !hasLoaded}
        <EmptyState tone="error" title="Failed to load promotions" description={error}>
            {#snippet action()}<Button variant="secondary" onclick={onRetry}>Retry</Button>{/snippet}
        </EmptyState>
    {:else if configs.length === 0}
        <EmptyState title="No promotion configurations" description="This project does not have any configured promotion flows yet." />
    {:else}
        <p class="m-0 text-compact text-content-tertiary" aria-live="polite">{groups.length} of {configs.length} configurations</p>
        {#if groups.length === 0}
            <EmptyState title="No promotions match the current filters" description="Try widening your filters or search.">
                {#snippet action()}<Link onclick={filters.clear}>Clear filters</Link>{/snippet}
            </EmptyState>
        {/if}
        <div class="flex flex-col gap-4">
            {#each groups as group (group.config.id)}
                {#snippet history()}
                    {#each group.promotions as promotion (promotion.id)}
                        <PromotionRow {promotion} fallbackFocus={() => decisionFocus(promotion)} />
                    {/each}
                {/snippet}
                <div data-promotion-group>
                <ExpandableGroup ariaLabel={`Promotion configuration ${group.config.id}`} triggerId={`promotion-group-${group.config.id}`}
                    bind:expanded={() => expanded[group.config.id] ?? false, (value) => expanded[group.config.id] = value}
                    bind:selectedValue={() => filters.selectedId, filters.select}
                    children={group.promotions.length ? history : undefined}>
                    {#snippet header()}
                        <span class="flex min-w-0 flex-col gap-2">
                            <span class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                                <span class="text-base font-semibold">{referenceLabel(group.config.source, landscapes)} → {referenceLabel(group.config.target, landscapes)}</span>
                                <span class="text-meta text-content-tertiary">{group.config.id}</span>
                            </span>
                            <span class="flex flex-wrap items-center gap-x-3 gap-y-2 text-compact text-content-secondary">
                                <span>{group.waiting} waiting</span>
                                {#if group.latestWaiting}
                                    <button type="button" aria-label={`Latest waiting promotion ${group.latestWaiting.id}${isApprovalPending(group.latestWaiting) ? ", approval pending" : ""}`}
                                        onclick={(event) => { event.stopPropagation(); expanded[group.config.id] = true; filters.select(group.latestWaiting?.id); }}
                                        class="inline-flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded-[var(--radius-sm)] border border-[var(--tag-teal-bd)] bg-[var(--tag-teal-bg)] px-2 py-1 text-[var(--tag-teal-fg)] focus-visible:outline-2 focus-visible:outline-outline-focus sm:max-w-96">
                                        <span class="shrink-0">Latest waiting:</span>
                                        <span title={group.latestWaiting.vector || group.latestWaiting.id} class="min-w-0 truncate font-mono">{vectorLabel(group.latestWaiting.vector) || group.latestWaiting.id}</span>
                                        {#if isApprovalPending(group.latestWaiting)}
                                            <span class="shrink-0 border-l border-current pl-2 text-meta font-semibold">Approval pending</span>
                                        {/if}
                                    </button>
                                {:else if group.promotions.length === 0}
                                    <span>{group.config.promotions.length ? "No matching promotions" : "No promotions yet"}</span>
                                {/if}
                                <span class="text-meta">{group.promotions.length}{group.promotions.length !== group.config.promotions.length ? ` of ${group.config.promotions.length} matching` : ""} promotion{group.config.promotions.length === 1 ? "" : "s"}</span>
                            </span>
                        </span>
                    {/snippet}
                </ExpandableGroup>
                </div>
            {/each}
        </div>
    {/if}
</section>

{#snippet footer()}{#if selected}<PromotionActions promotion={selected} fallbackFocus={() => panelOpen ? panelCloseFocus : document.getElementById("promotions-view-title") ?? undefined} />{/if}{/snippet}
<SidePanel open={panelOpen} title={selected?.id ?? "Promotion"} onClose={closePanel}
    width={panelDimensions.width} onWidthChange={panelDimensions.setWidth} modal={!desktop.current} focusKey={panelFocusKey}
    bind:closeFocusElement={panelCloseFocus}
    footer={selected && canChangePromotion(selected) ? footer : undefined}>
    <div bind:this={feedbackTarget} class="contents"></div>
    {#if selected}<PromotionDetail {projectId} promotion={selected} {landscapes} />{/if}
</SidePanel>
