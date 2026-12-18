import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useParams } from "@tanstack/react-router";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import {
  AdministratorState,
  OrganisationService,
} from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { LinkCard } from "../../ui/LinkCard";
import { Page } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { type NewLink, takeNewLink } from "./newLink";

const dateFormat = new Intl.DateTimeFormat("en-GB", { dateStyle: "long" });

export function OrganisationPage() {
  const { t } = useLingui();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const query = useQuery(OrganisationService.method.getOrganisationBySlug, { slug });
  // The initialiser takes the link once. Strict Mode keeps the result of its first call, and a
  // reload finds nothing to take. The page never shows two organisations without a remount,
  // because a link only arrives from the form or the list.
  const [taken] = useState<NewLink | undefined>(() => takeNewLink(slug));
  // A reset link lives in this state only, so a reload drops it like an invite link.
  const [reset, setReset] = useState<NewLink | undefined>(undefined);
  const link = reset ?? taken;
  const createResetLink = useMutation(MemberService.method.createResetLink);

  const organisation = query.data?.organisation;
  const breadcrumbs = [
    { label: t`Organisations`, href: "/admin/organisations" },
    { label: organisation?.name ?? slug },
  ];

  if (organisation === undefined) {
    const notFound = query.error?.code === Code.NotFound;
    return (
      <Page title={slug} breadcrumbs={breadcrumbs} section="installation">
        {query.error === null ? (
          <Progress label={t`Loading`} />
        ) : (
          <>
            <Alert>
              {notFound
                ? t`This organisation does not exist.`
                : t`Something went wrong. Try again.`}
            </Alert>
            {notFound ? null : <Button onPress={() => void query.refetch()}>{t`Try again`}</Button>}
          </>
        )}
      </Page>
    );
  }

  async function newResetLink(accountId: string) {
    if (organisation === undefined) return;
    const response = await createResetLink.mutateAsync({
      organisationId: organisation.id,
      accountId,
    });
    const created = response.link;
    if (created?.expireTime === undefined) return;
    setReset({
      slug: organisation.slug,
      url: created.url,
      email: created.email,
      expires: timestampDate(created.expireTime),
    });
  }

  const administrators = organisation.administrators
    .map((administrator) => {
      if (administrator.state === AdministratorState.ACTIVE)
        return t`${administrator.email}, active`;
      return administrator.state === AdministratorState.INVITE_EXPIRED
        ? t`${administrator.email}, invite expired`
        : t`${administrator.email}, invited`;
    })
    .join("; ");
  const activeAdministrators = organisation.administrators.filter(
    (administrator) => administrator.state === AdministratorState.ACTIVE,
  );
  const details = [
    { term: t`Address`, value: `${window.location.host}/${organisation.slug}` },
    {
      term: t`Administrators`,
      value: (
        <>
          {administrators}
          {activeAdministrators.map((administrator) => (
            <div key={administrator.accountId}>
              <Button
                variant="plain"
                onPress={() => void newResetLink(administrator.accountId).catch(() => undefined)}
              >
                {t`New reset link`}
              </Button>
            </div>
          ))}
        </>
      ),
    },
    {
      term: t`Created`,
      value: organisation.createTime
        ? dateFormat.format(timestampDate(organisation.createTime))
        : "",
    },
  ];

  return (
    <Page title={organisation.name} breadcrumbs={breadcrumbs} section="installation">
      {createResetLink.error === null ? null : <Alert>{t`Something went wrong. Try again.`}</Alert>}
      {link === undefined ? null : (
        <LinkCard
          title={t`Send this link to ${link.email}`}
          expires={link.expires}
          url={link.url}
        />
      )}
      <dl className="max-w-[720px] overflow-hidden rounded-lg border border-border-subtle bg-surface-default">
        {details.map((detail) => (
          <div
            key={detail.term}
            className="flex min-h-[50px] flex-col gap-1 border-t border-border-subtle px-4 py-3.5 first:border-t-0 lg:flex-row lg:items-baseline lg:gap-4 lg:px-6"
          >
            <dt className="shrink-0 text-body-regular text-text-secondary lg:w-40">
              {detail.term}
            </dt>
            <dd className="min-w-0 break-words text-body-regular text-text-primary">
              {detail.value}
            </dd>
          </div>
        ))}
      </dl>
    </Page>
  );
}
