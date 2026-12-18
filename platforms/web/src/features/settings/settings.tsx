import { useLingui } from "@lingui/react/macro";
import { useParams } from "@tanstack/react-router";
import { EmptyCanvas } from "../../ui/EmptyCanvas";
import { Page, useShell } from "../../ui/Page";

// The guard builds the settings navigation. Sign-in and Security stay inactive pages without a
// request (web spec §5e, §9i). Members and Roles belong to the members feature.
function InactiveSettingsPage({ title }: { title: string }) {
  const { t } = useLingui();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const shell = useShell();
  const name = shell.organisations.find((organisation) => organisation.href === `/${slug}`)?.name;

  return (
    <Page
      title={title}
      breadcrumbs={[{ label: name ?? slug, href: `/${slug}` }, { label: t`Settings` }]}
      section="settings"
    >
      <EmptyCanvas />
    </Page>
  );
}

export function SignInPage() {
  const { t } = useLingui();
  return <InactiveSettingsPage title={t`Sign-in`} />;
}

export function SecurityPage() {
  const { t } = useLingui();
  return <InactiveSettingsPage title={t`Security`} />;
}
