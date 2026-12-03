<script lang="ts">
    import { Tag } from "@konfidence/design-system/components";
    import type { StatusTone } from "./status-cell.types.js";

    interface Props {
        label: string;
        tone: StatusTone;
    }
    let { label, tone }: Props = $props();
</script>

<Tag status={tone} shape="pill" variant="filled" size="md" showDot>{label}</Tag>
