<script lang="ts">
    import { Button } from "@konfidence/design-system/components";

    let { host = $bindable(), title, height = 320 }: { host?: HTMLDivElement; title: string; height?: number } = $props();
    let availableWidth = $state(0);
    let viewportWidth = $state(0);
    const id = $props.id();

    // Native dragging owns the inline width. Controls update that same element,
    // and size bindings keep the slider in sync without remounting the sandbox.
    const setWidth = (width?: number): void => {
        if (!host) {return;}
        if (width === undefined) {host.style.removeProperty("width");}
        else {host.style.width = `${Math.min(width, availableWidth)}px`;}
    };
</script>

<div bind:clientWidth={availableWidth} class="min-w-0">
    <div class="mb-3 flex flex-wrap items-center gap-2 text-meta text-content-secondary">
        <label for={id}>Width</label>
        <input id={id} type="range" aria-label={`Preview width: ${title}`} min={Math.min(240, availableWidth)} max={availableWidth} step="1" value={viewportWidth} oninput={(event) => setWidth(Number(event.currentTarget.value))} class="min-w-0 flex-1 accent-outline-focus" />
        <output for={id} class="w-14 shrink-0 text-right tabular-nums">{viewportWidth} px</output>
        <Button variant="ghost" onclick={() => setWidth(390)}>Mobile</Button>
        <Button variant="ghost" onclick={() => setWidth()}>Full width</Button>
    </div>
    <!-- Reserve height before lazy loading so frames do not move hash destinations.
         Bound resizing also keeps narrow parent layouts free of horizontal overflow. -->
    <div bind:this={host} bind:offsetWidth={viewportWidth} style:height={`${height}px`} class="min-h-32 w-full min-w-[min(240px,100%)] max-w-full resize overflow-hidden rounded-base border border-outline-subtle bg-surface-default"></div>
    <p class="mt-2 text-meta text-content-tertiary">Drag the bottom-right corner to resize, or choose a width above.</p>
</div>
