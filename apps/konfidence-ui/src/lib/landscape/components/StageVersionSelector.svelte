<script lang="ts">
    import "@ui5/webcomponents/dist/Icon.js";
    import "@ui5/webcomponents-icons/dist/accept.js";
    import { StatusBadge } from "@konfidence/design-system/components";
    import type { Stage } from "#lib/konfidence-api/types.ts";
    import { vectorTag } from "#lib/konfidence-api/vector-content.ts";
    import { stageVersion } from "#lib/landscape/stage-view.svelte.ts";
    import type { StageRole, StageView } from "#lib/landscape/stage-view.svelte.ts";
    import { stageStatuses } from "#lib/landscape/stageStatus.ts";

    interface Props {
        stage: Stage;
        view: StageView;
    }

    let { stage, view }: Props = $props();

    const ROLES: readonly StageRole[] = ["target", "active"];
    const LABELS: Record<StageRole, string> = { active: "Active", target: "Target" };
    const PURPOSES: Record<StageRole, string> = { active: "Serving traffic", target: "Desired state" };

    const bothPresent = $derived(
        stage.targetStageVersion !== undefined && stage.activeStageVersion !== undefined,
    );
    const sameVersion = $derived(
        bothPresent && stage.targetStageVersion?.id === stage.activeStageVersion?.id,
    );
</script>

<div class="stage-versions flex flex-col gap-3">
    <div class="flex items-center justify-between gap-2 text-compact">
        <span class="font-semibold text-content-primary">Stage versions</span>
        {#if bothPresent}
            <span class="text-meta text-content-secondary"
                >{sameVersion ? "= Same version" : "≠ Different versions"}</span
            >
        {/if}
    </div>
    <div class="version-cards" role="group" aria-label="Select stage version">
        {#each ROLES as role (role)}
            {@const version = stageVersion(stage, role)}
            <button
                type="button"
                class="version-card focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-outline-focus"
                aria-pressed={view.role === role}
                disabled={version === undefined}
                onclick={() => (view.role = role)}
            >
                <span class="flex items-center justify-between gap-1 text-compact font-semibold">
                    {LABELS[role]} version
                    <span class="version-check" aria-hidden="true">
                        <ui5-icon name="accept"></ui5-icon>
                    </span>
                </span>
                {#if version}
                    <span class="text-meta text-content-secondary">{PURPOSES[role]}</span>
                    <span class="version-id">{version.id}</span>
                    <span class="version-id">{vectorTag(version.vector)} · Gen {version.stageGeneration}</span>
                    <StatusBadge class="self-start" status={stageStatuses[version.status].badge}
                        >{stageStatuses[version.status].label}</StatusBadge
                    >
                {:else}
                    <span class="text-meta text-content-secondary"
                        >No {LABELS[role].toLowerCase()} version yet</span
                    >
                {/if}
            </button>
        {/each}
    </div>
    {#if view.role}
        <p
            class="m-0 text-meta text-content-secondary [overflow-wrap:anywhere]"
            aria-live="polite"
            data-testid="stage-version-context"
        >
            <strong class="font-semibold text-content-primary">Viewing {LABELS[view.role]} version</strong>
            · {PURPOSES[view.role]}{#if sameVersion}{` · Also ${LABELS[view.role === "target" ? "active" : "target"]}`}{/if}
        </p>
    {/if}
</div>

<style>
    .stage-versions {
        container-type: inline-size;
    }

    .version-cards {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
        gap: var(--space-2);
    }

    @container (max-width: 25rem) {
        .version-cards {
            grid-template-columns: minmax(0, 1fr);
        }
    }

    .version-card {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        min-width: 0;
        padding: var(--space-3);
        border: 1px solid var(--border-default);
        border-radius: var(--radius-md);
        background: var(--surface-default);
        color: var(--text-primary);
        font: inherit;
        text-align: left;
        cursor: pointer;
    }

    .version-card:hover:enabled {
        background: var(--surface-subtle);
    }

    .version-card:disabled {
        border-style: dashed;
        color: var(--text-tertiary);
        cursor: not-allowed;
    }

    .version-card[aria-pressed="true"] {
        border-color: var(--amber-500);
        background: var(--selection-bg);
        box-shadow: inset 0 0 0 1px var(--amber-500);
    }

    .version-check {
        display: flex;
        flex-shrink: 0;
        align-items: center;
        justify-content: center;
        width: 1rem;
        height: 1rem;
        border: 1px solid var(--border-default);
        border-radius: var(--radius-pill);
    }

    .version-check ui5-icon {
        width: 0.75rem;
        height: 0.75rem;
        visibility: hidden;
    }

    [aria-pressed="true"] .version-check {
        border-color: var(--amber-500);
        background: var(--btn-primary-bg);
        color: var(--btn-primary-fg);
    }

    [aria-pressed="true"] .version-check ui5-icon {
        visibility: visible;
    }

    .version-id {
        font-family: var(--font-mono);
        font-size: var(--font-size-meta);
        overflow-wrap: anywhere;
    }
</style>
