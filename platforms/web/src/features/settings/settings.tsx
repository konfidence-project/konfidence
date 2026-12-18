import { useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useParams } from "@tanstack/react-router";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { EmptyState } from "../../ui/EmptyState";
import { Page } from "../../ui/Page";

// The settings of one organisation (web spec §9d).
export function SettingsPage() {
  const { t } = useLingui();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  // The guard above has read the list, so this finds it in the cache.
  const mine = useQuery(MemberService.method.listMyOrganisations);
  const name = mine.data?.organisations.find((organisation) => organisation.slug === slug)?.name;

  return (
    <Page
      title={t`Settings`}
      breadcrumbs={[{ label: name ?? slug, href: `/${slug}` }, { label: t`Settings` }]}
      section="settings"
    >
      <EmptyState title={t`No settings yet`} />
    </Page>
  );
}
