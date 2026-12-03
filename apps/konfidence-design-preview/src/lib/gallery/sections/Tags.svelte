<script lang="ts">
    import { Tag } from "@konfidence/design-system/components";
    import type { TagColor, TagShape, TagSize, TagVariant } from "@konfidence/design-system/components";
    import Sample from "../Sample.svelte";
    import Section from "../Section.svelte";

    let { name = "Tag" }: { name?: string } = $props();

    const examples: { color: TagColor; label: string; icon: string }[] = [
        { color: "teal", icon: "navigation-right-arrow", label: "Promotion" },
        { color: "amber", icon: "list", label: "Migration" },
        { color: "green", icon: "accept", label: "Test" },
        { color: "blue", icon: "upload-to-cloud", label: "Activation" },
        { color: "slate", icon: "key", label: "Deploy" },
        { color: "violet", icon: "switch-classes", label: "Feature Toggle" },
        { color: "red", icon: "refresh", label: "Rollback" },
        { color: "orange", icon: "alert", label: "Incident" },
        { color: "lime", icon: "alert", label: "Build" },
        { color: "pink", icon: "accept", label: "Approval" },
        { color: "cyan", icon: "search", label: "Scan" },
        { color: "indigo", icon: "action-settings", label: "Config" },
    ];
    const colors: readonly TagColor[] = ["neutral", ...examples.map((example) => example.color)];
    const shapes: readonly TagShape[] = ["rounded", "pill"];
    const variants: readonly TagVariant[] = ["subtle", "filled"];
    const sizes: readonly TagSize[] = ["xs", "sm", "md", "lg"];
    const statuses = ["healthy", "warning", "degraded", "error", "promoting", "deploying", "queued", "waiting", "ready", "blocked", "active", "succeeded", "failed", "rejected", "superseded"];
    let feedback = $state("Select a tag to try the interaction.");
</script>

<Section id={name} title={name} subtitle="One Tag for metadata and status displays. Color, shape, appearance, size, icon, dot, motion and interaction are independent options.">
    <div class="stack flex flex-col gap-5">
    <Sample title="Metadata">
        <div class="flex w-full flex-col gap-5">
            <div class="flex flex-wrap items-center gap-3" data-tag-palettes>
                {#each examples as example (example.color)}
                    <Tag color={example.color} icon={example.icon}>{example.label}</Tag>
                {/each}
            </div>
            <div class="border-t border-outline-subtle pt-4">
                <p class="mb-3 text-compact font-semibold">Icon and content</p>
                <div class="flex flex-wrap items-center gap-3">
                    <Tag color="teal" icon="navigation-right-arrow">Promotion</Tag>
                    <Tag color="teal">Promotion</Tag>
                    <Tag mono>US-30</Tag>
                    <Tag mono>sha:9f3c1ba</Tag>
                </div>
            </div>
            <div class="border-t border-outline-subtle pt-4" id="tag-sizes">
                <p class="mb-3 text-compact"><strong>Compact sizes</strong> — XS: 20px · S: 24px (default), both with 12px text.</p>
                <div class="flex flex-col gap-3">
                    <div class="flex flex-wrap items-center gap-3">
                        <span class="w-4 text-meta text-content-secondary">XS</span>
                        <Tag mono size="xs">US-30</Tag>
                        <Tag color="teal" size="xs" icon="navigation-right-arrow">Promotion</Tag>
                    </div>
                    <div class="flex flex-wrap items-center gap-3">
                        <span class="w-4 text-meta text-content-secondary">S</span>
                        <Tag mono>US-30</Tag>
                        <Tag color="teal" icon="navigation-right-arrow">Promotion</Tag>
                    </div>
                </div>
            </div>
            <div class="border-t border-outline-subtle pt-4">
                <p class="mb-3 text-compact"><strong>Interaction (optional)</strong> — Hover, pressed and keyboard focus states; buttons for actions, links for navigation.</p>
                <div class="flex flex-wrap items-center gap-3">
                    <Tag mono size="xs" interactive onclick={() => feedback = "Region US-30 selected"}>US-30</Tag>
                    <Tag color="teal" interactive wrap onclick={() => feedback = "Latest waiting promotion v2.14.0 opened"}>Latest waiting: <span class="font-mono">v2.14.0</span> · 5 min ago</Tag>
                    <Tag color="teal" icon="navigation-right-arrow" interactive onclick={() => feedback = "Promotion selected"}>Promotion</Tag>
                    <Tag color="teal" interactive disabled>Latest waiting: unavailable</Tag>
                    <Tag color="teal" size="xs" href="#tag-sizes">View sizes</Tag>
                </div>
                <p class="mt-3 text-meta text-content-secondary"><output aria-live="polite" data-tag-feedback>{feedback}</output></p>
            </div>
        </div>
    </Sample>

    <Sample title="Appearances and shapes" description="Rounded corners or a pill; subtle or filled surfaces. Shape never changes typography or spacing.">
        <div class="flex w-full flex-col gap-5">
            {#each shapes as shape (shape)}
                {#each variants as variant (variant)}
                    <div>
                        <p class="mb-3 text-meta text-content-secondary capitalize">{shape} · {variant}</p>
                        <div class="flex flex-wrap items-center gap-3">
                            {#each colors as color (color)}
                                <Tag {color} {shape} {variant} size="md">{color}</Tag>
                            {/each}
                        </div>
                    </div>
                {/each}
            {/each}
            <div>
                <p class="mb-3 text-compact"><strong>All sizes</strong> — XS: 20px · S: 24px · M: approximately 27px · L: approximately 32px with 13px text.</p>
                {#each shapes as shape (shape)}
                    <div class="mb-3 flex flex-wrap items-center gap-3">
                        {#each sizes as size (size)}
                            <Tag color="teal" {shape} {size} icon="accept" showDot>{size.toUpperCase()}</Tag>
                        {/each}
                    </div>
                {/each}
            </div>
        </div>
    </Sample>

    <Sample title="States and dots" description="Status supplies a color fallback, not a shape or interaction mode. An explicit color wins; dot visibility and animation are independent.">
        <div class="flex w-full flex-col gap-5">
            {#each variants as variant (variant)}
                <div class="flex flex-wrap items-center gap-3">
                    {#each statuses as status (status)}
                        <Tag {status} {variant} shape="pill" size="md" showDot>{status}</Tag>
                    {/each}
                </div>
            {/each}
            <div class="flex flex-wrap items-center gap-3" data-tag-dot-options>
                <Tag status="waiting" variant="filled" shape="pill" size="md">No dot</Tag>
                <Tag status="waiting" variant="filled" shape="pill" size="md" showDot>Static</Tag>
                <Tag status="waiting" variant="filled" shape="pill" size="md" showDot animated>Animated</Tag>
                <Tag status="healthy" variant="subtle" shape="pill" size="lg" showDot animated>Healthy</Tag>
                <Tag status="unknown" variant="filled" shape="pill" size="md" showDot>Unknown</Tag>
                <Tag status="error" color="blue" variant="filled" shape="pill" size="md" showDot>Color override</Tag>
            </div>
            <div class="flex flex-wrap items-center gap-3">
                <Tag status="waiting" color="teal" variant="filled" shape="pill" size="lg" icon="navigation-right-arrow" showDot animated interactive onclick={() => feedback = "Waiting promotion selected"}>Open waiting promotion</Tag>
                <Tag status="healthy" variant="filled" shape="rounded" icon="accept" showDot href="#tag-sizes">Healthy details</Tag>
                <Tag status="waiting" variant="filled" shape="pill" icon="accept" showDot interactive disabled>Unavailable</Tag>
            </div>
            <p class="text-meta text-content-secondary"><output aria-live="polite">{feedback}</output> Reduced motion disables the dot pulse.</p>
        </div>
    </Sample>
    </div>
</Section>
