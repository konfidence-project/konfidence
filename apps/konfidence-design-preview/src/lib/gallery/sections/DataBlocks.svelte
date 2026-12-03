<script lang="ts">
    import {
        Table,
        TableCell,
        TableHeaderCell,
        TableRow,
        Tag,
    } from "@konfidence/design-system/components";
    import Sample from "../Sample.svelte";
    import Section from "../Section.svelte";

    let { name = "Table" }: { name?: string } = $props();

    interface DemoDeployment {
        id: string;
        artifact: string;
        version: string;
        stage: string;
        status: "healthy" | "warning" | "degraded" | "deploying" | "queued" | "error";
        touchedBy: string;
    }

    const DEPLOYMENTS: readonly DemoDeployment[] = [
        {
            artifact: "kden-cli",
            id: "d-001",
            stage: "prod",
            status: "healthy",
            touchedBy: "kaya@example.com",
            version: "v1.4.2",
        },
        {
            artifact: "kden-api",
            id: "d-002",
            stage: "staging",
            status: "deploying",
            touchedBy: "mike@example.com",
            version: "v1.5.0-rc.1",
        },
        {
            artifact: "kden-ui",
            id: "d-003",
            stage: "prod",
            status: "warning",
            touchedBy: "casey@example.com",
            version: "v0.9.7",
        },
        {
            artifact: "kden-mock-api",
            id: "d-004",
            stage: "dev",
            status: "queued",
            touchedBy: "alex@example.com",
            version: "v0.2.1",
        },
    ];

    let selectedId = $state<string | undefined>("d-004");

    type SortKey = "artifact" | "version" | "stage";
    let sortKey = $state<SortKey>("artifact");
    let sortDir = $state<"ascending" | "descending">("ascending");

    const sorted = $derived.by(() => {
        const rows = [...DEPLOYMENTS];
        rows.sort((left, right) => {
            const cmp = left[sortKey].localeCompare(right[sortKey]);
            return sortDir === "ascending" ? cmp : -cmp;
        });
        return rows;
    });

    const cycle = (key: SortKey): void => {
        if (sortKey !== key) {
            sortKey = key;
            sortDir = "ascending";
        } else {
            sortDir = sortDir === "ascending" ? "descending" : "ascending";
        }
    };

    const sortState = (key: SortKey): "ascending" | "descending" | "none" =>
        sortKey === key ? sortDir : "none";
</script>

<Section
    id={name}
    title={name}
    subtitle="Table primitives composed with sortable headers, keyboard-selectable rows, a sticky header and embedded <Tag> states."
>
    <div class="stack flex flex-col gap-5">
        <Sample
            title="Sortable, selectable table"
            description="Select a row by click, Enter or Space. Selection keeps its amber background and left marker on hover. Tab shows the independent amber focus outline. Click a column header to change the sort."
        >
            <div class="table-wrap w-full">
                <Table caption="Artifact deployments">
                    {#snippet header()}
                        <TableRow>
                            <TableHeaderCell
                                sort={sortState("artifact")}
                                onsort={() => cycle("artifact")}
                            >Artifact</TableHeaderCell>
                            <TableHeaderCell
                                sort={sortState("version")}
                                onsort={() => cycle("version")}
                            >Version</TableHeaderCell>
                            <TableHeaderCell
                                sort={sortState("stage")}
                                onsort={() => cycle("stage")}
                            >Stage</TableHeaderCell>
                            <TableHeaderCell>Status</TableHeaderCell>
                            <TableHeaderCell>Touched by</TableHeaderCell>
                        </TableRow>
                    {/snippet}
                    {#snippet body()}
                        {#each sorted as row (row.id)}
                            <TableRow
                                onselect={() => (selectedId = row.id)}
                                selected={row.id === selectedId}
                            >
                                <TableCell>{row.artifact}</TableCell>
                                <TableCell>{row.version}</TableCell>
                                <TableCell>{row.stage}</TableCell>
                                <TableCell>
                                    <Tag status={row.status} shape="pill" variant="filled" size="md" showDot>{row.status}</Tag>
                                </TableCell>
                                <TableCell>{row.touchedBy}</TableCell>
                            </TableRow>
                        {/each}
                    {/snippet}
                </Table>
            </div>
            {#if selectedId}
                <p class="log m-0 rounded-md bg-surface-subtle px-2 py-[3px] font-mono text-meta text-content-secondary">Selected: <b>{selectedId}</b></p>
            {/if}
        </Sample>

    </div>
</Section>
