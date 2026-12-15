<script lang="ts">
    import { Button, SidePanel } from "@konfidence/design-system/components";
    import Sample from "../Sample.svelte";
    import Section from "../Section.svelte";

    let { name = "SidePanel" }: { name?: string } = $props();

    let panelOpen = $state(false);
    let footerOpen = $state(false);
    let toolbarOpen = $state(false);
</script>

<Section
    id="overlays"
    title={name}
    subtitle="Right-anchored details drawer with optional toolbar and footer."
>
    <div class="stack flex flex-col gap-5">
        <Sample
            title="SidePanel — details drawer"
            previewHeight={480}
            description="Right-anchored, modal, dismissable via backdrop, ESC, or the close button."
        >
            <Button variant="primary" onclick={() => (panelOpen = true)}>Open details</Button>
            <SidePanel bind:open={panelOpen} title="Deployment d-001">
                <p class="paragraph mb-3 text-compact leading-[1.5] text-content-secondary">
                    Konfidence's <code>&lt;SidePanel&gt;</code> uses Skeleton Dialog
                    to handle the focus trap,
                    <kbd>Esc</kbd> to close, and the tinted backdrop.
                </p>
                <p class="paragraph mb-3 text-compact leading-[1.5] text-content-secondary">
                    Pass a <code>footer</code> snippet for confirm/dismiss actions.
                </p>
            </SidePanel>
        </Sample>

        <Sample
            title="SidePanel — with footer"
            previewHeight={480}
            description="Footer snippet is anchored to the bottom of the panel."
        >
            <Button variant="secondary" onclick={() => (footerOpen = true)}>Open with footer</Button>
            <SidePanel bind:open={footerOpen} title="Confirm deployment">
                <p class="paragraph mb-3 text-compact leading-[1.5] text-content-secondary">
                    You are about to promote <b>kden-api v1.5.0-rc.1</b> to <b>staging</b>.
                    This is a demo dialog — nothing will actually change.
                </p>
                {#snippet footer()}
                    <div class="footer flex justify-end gap-2">
                        <Button variant="ghost" onclick={() => (footerOpen = false)}>Cancel</Button>
                        <Button variant="primary" onclick={() => (footerOpen = false)}>Promote</Button>
                    </div>
                {/snippet}
            </SidePanel>
        </Sample>

        <Sample
            title="SidePanel — with toolbar"
            previewHeight={480}
            description="Toolbar snippet stays below the header while the content scrolls."
        >
            <Button variant="secondary" onclick={() => (toolbarOpen = true)}>Open with toolbar</Button>
            <SidePanel bind:open={toolbarOpen} title="Stage dev-eu10">
                {#snippet toolbar()}
                    <p class="paragraph my-3 text-compact text-content-secondary">
                        Fixed controls, such as a version selector or tabs, go here.
                    </p>
                {/snippet}
                {#each { length: 12 }, index (index)}
                    <p class="paragraph mb-3 text-compact leading-[1.5] text-content-secondary">
                        Scrolling content line {index + 1}.
                    </p>
                {/each}
            </SidePanel>
        </Sample>
    </div>
</Section>

<style>
    .paragraph code,
    .paragraph kbd {
        font-family: var(--font-mono);
        font-size: 0.92em;
        padding: 1px 5px;
        border-radius: 4px;
        background: var(--surface-subtle);
        color: var(--text-primary);
    }
</style>
