<script lang="ts">
    import type { ComponentProps } from "svelte";
    import LandscapeOverview from "./LandscapeOverview.svelte";
    import { providePromotionMutations } from "#lib/promotions/promotion-mutations.svelte.ts";
    import { providePromotionActions } from "#lib/promotions/promotion-actions.svelte.ts";

    let props: ComponentProps<typeof LandscapeOverview> = $props();
    providePromotionMutations();
    providePromotionActions(() => props.projectId, {
        get data() { return props.promotionConfigs; },
        get error() { return props.promotionConfigsError ? { message: props.promotionConfigsError } : undefined; },
        get loading() { return props.status === "loading"; },
        reload: () => props.onRefreshPromotionConfigs?.(),
    });
</script>

<LandscapeOverview {...props} />
