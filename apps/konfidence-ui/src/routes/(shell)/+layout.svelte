<script lang="ts">
    import type { Snippet } from "svelte";
    import { beforeNavigate, goto } from "$app/navigation";
    import { resolve } from "$app/paths";
    import { page } from "$app/state";
    import { AppShell, Link, TopBar } from "@konfidence/design-system/components";
    import { mode } from "mode-watcher";
    import {
        EMBEDDED_ON,
        EMBEDDED_QUERY,
        isEmbedded,
    } from "#lib/shell/embedded.ts";
    import ProjectsProvider from "#lib/projects/ProjectsProvider.svelte";
    import ProjectsContent from "#lib/projects/components/ProjectsContent.svelte";
    import ProjectSelector from "#lib/shell/ProjectSelector.svelte";
    import SideNav from "#lib/shell/SideNav.svelte";
    import ThemeSwitcher from "#lib/shell/ThemeSwitcher.svelte";
    import UserMenu from "#lib/shell/UserMenu.svelte";
    import { KONFIDENCE_API_DOCS_URL } from "#lib/konfidence-api/client.ts";
    import { providePromotionMutations } from "#lib/promotions/promotion-mutations.svelte.ts";

    providePromotionMutations();

    /**
     * Authenticated shell layout.
     *
     * - Discovers accessible projects after authentication and provides their
     *   loading state and URL-validated selection through context.
     * - Renders `<AppShell>` (from `@konfidence/design-system`) unless the URL
     *   carries `?embedded=1`, in which case the page owns the full viewport
     *   (host-integration mode).
     * - Keeps `?embedded=1` sticky across client-side navigation via
     *   `beforeNavigate` so internal `<a>` and `goto()` calls preserve it.
     *   Skips navigations that will unload the page (external links, full
     *   page reloads) since `goto()` can't target those.
     */
    interface Props {
        children: Snippet;
    }

    let { children }: Props = $props();

    const embedded = $derived(isEmbedded(page.url));
    const canvasPage = $derived(
        page.route.id === "/(shell)/projects/[projectId]/landscape",
    );
    const shellLayout = $derived(canvasPage ? "canvas" : "scroll");

    const logoSrc = $derived(
        mode.current === "dark" ? "/logos/logo-dark.svg" : "/logos/logo-light.svg",
    );

    beforeNavigate((navigation) => {
        if (!embedded || !navigation.to || navigation.willUnload) {
            return;
        }
        const target = navigation.to.url;
        if (target.searchParams.get(EMBEDDED_QUERY) === EMBEDDED_ON) {
            return;
        }
        navigation.cancel();
        const next = new globalThis.URL(target);
        next.searchParams.set(EMBEDDED_QUERY, EMBEDDED_ON);
        // eslint-disable-next-line svelte/no-navigation-without-resolve -- the target URL is already resolved by SvelteKit; we only re-attach the ?embedded=1 flag before navigating.
        void goto(next, { replace: navigation.type === "leave" });
    });
</script>

<ProjectsProvider>
    {#if embedded}
        <main
            class={canvasPage ? "h-dvh min-h-0" : "min-h-dvh"}
            data-testid="embedded-main"
        >
            <ProjectsContent>{@render children()}</ProjectsContent>
        </main>
    {:else}
        <AppShell layout={shellLayout}>
            {#snippet topbar({ toggleDrawer })}
                <TopBar onHamburger={toggleDrawer}>
                    {#snippet logo()}
                        <a
                            href={resolve("/(shell)")}
                            aria-label="Konfidence home"
                            data-testid="brand-home"
                        >
                            <img
                                class="topbar__logo"
                                src={logoSrc}
                                alt="Konfidence"
                            />
                        </a>
                    {/snippet}
                    {#snippet switcher()}
                        <ProjectSelector />
                    {/snippet}
                    {#snippet actions()}
                        <Link href={KONFIDENCE_API_DOCS_URL} target="_blank" rel="noopener noreferrer" data-testid="api-explorer">API Explorer</Link>
                        <ThemeSwitcher />
                        <UserMenu />
                    {/snippet}
                </TopBar>
            {/snippet}

            {#snippet sidebar({ closeDrawer })}
                <SideNav closeDrawer={closeDrawer} />
            {/snippet}

            {#snippet main()}
                <ProjectsContent>{@render children()}</ProjectsContent>
            {/snippet}
        </AppShell>
    {/if}
</ProjectsProvider>
