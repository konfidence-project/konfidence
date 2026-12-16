<script lang="ts">
    import type { HTMLTextareaAttributes } from "svelte/elements";

    interface Props extends Omit<HTMLTextareaAttributes, "class" | "value" | "children"> {
        value?: string;
        class?: string;
    }

    let { value = $bindable(""), class: className, ...rest }: Props = $props();
</script>

<textarea
    {...rest}
    bind:value
    class={[
        "w-full resize-y rounded-[var(--input-radius)] border border-[color:var(--input-bd)] bg-[color:var(--input-bg)] px-3 py-2 text-compact text-[color:var(--input-fg)]",
        "focus-visible:border-[color:var(--border-strong)] focus-visible:shadow-[var(--focus-ring)] focus-visible:outline-none",
        "disabled:cursor-not-allowed disabled:opacity-50",
        className,
    ]}
></textarea>
