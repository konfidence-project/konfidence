<script lang="ts">
    import type { PromotionGate } from "./gates.ts";
    import { gateLabel, gateStateLabel, gateTone, isPendingApproval, satisfiedCount } from "./gates.ts";
    import { formatTimestamp } from "./format-timestamp.ts";

    const toneClasses = {
        error: { icon: "bg-status-error-bg text-status-error-fg", label: "text-status-error-fg" },
        healthy: { icon: "bg-status-healthy-bg text-status-healthy-fg", label: "text-status-healthy-fg" },
        queued: { icon: "bg-status-queued-bg text-status-queued-fg", label: "text-content-secondary" },
    };
    const stateIcons: Record<string, string> = { Error: "!", Satisfied: "✓" };

    interface Props { gates?: readonly PromotionGate[]; approvalRequired?: boolean; }
    let { gates, approvalRequired = true }: Props = $props();
</script>

<section aria-label="Gates" class="flex flex-col gap-3">
    <h3 class="m-0 text-meta font-semibold uppercase tracking-wide text-content-tertiary">Gates</h3>
    {#if gates?.length}
        <ul class="m-0 flex list-none flex-col gap-2 p-0">
            {#each gates as gate (gate.type)}
                {@const tone = gateTone(gate)}
                {@const label = gateLabel(gate)}
                {@const stateLabel = gateStateLabel(gate)}
                {@const pendingApproval = approvalRequired && isPendingApproval(gate)}
                <li class={["flex min-w-0 items-start gap-3 rounded-[var(--radius-sm)] p-3", pendingApproval && "bg-[var(--tag-amber-bg)]"]}>
                    <span aria-hidden="true" class={["flex size-7 shrink-0 items-center justify-center rounded-[var(--radius-sm)] font-semibold", toneClasses[tone].icon]}>{stateIcons[gate.state] ?? "−"}</span>
                    <div class="flex min-w-0 grow flex-col gap-1 [overflow-wrap:anywhere]">
                        <span class="flex flex-wrap items-center gap-2 text-compact font-medium">
                            <span title={gate.type}>{label}</span>
                            {#if pendingApproval}<span class="rounded-[var(--radius-sm)] bg-status-warning-bg px-1.5 py-0.5 text-meta text-status-warning-fg">Approval required</span>{/if}
                        </span>
                        {#if label !== gate.type}<span class="font-mono text-meta text-content-tertiary">{gate.type}</span>{/if}
                        {#if gate.message}<span class="text-compact text-content-secondary">{gate.message}</span>{/if}
                        {#if gate.reason}<span class="text-meta text-content-tertiary">Reason: {gate.reason}</span>{/if}
                        {#if gate.setBy}<span class="text-meta text-content-tertiary">Recorded by {gate.setBy}</span>{/if}
                        {#if gate.setAt}<span class="text-meta text-content-tertiary">Recorded at {formatTimestamp(gate.setAt)}</span>{/if}
                    </div>
                    <span class={["shrink-0 text-compact", toneClasses[tone].label]}>{stateLabel}</span>
                </li>
            {/each}
        </ul>
        <p class="m-0 text-compact text-content-secondary">{satisfiedCount(gates)} of {gates.length} gates satisfied</p>
    {:else}
        <p class="m-0 text-compact text-content-secondary">{gates === undefined ? "Gate information is unavailable" : "No gates recorded"}</p>
    {/if}
</section>
