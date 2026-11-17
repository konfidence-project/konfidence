<script lang="ts">
    import ChangeList from "../ChangeList.svelte";

    const items = [
        { id: "added", name: "added", newValue: "full new", oldValue: "hidden", state: "added" as const },
        { id: "removed", name: "removed", newValue: "hidden", oldValue: "full old", state: "removed" as const },
    ];
</script>

{#snippet renderValue(value: string | boolean, item: { name: string }, side: "old" | "new")}
    <button type="button" aria-label={`${item.name} ${side}`}>{value}</button>
{/snippet}
<ChangeList {items} {renderValue} />
