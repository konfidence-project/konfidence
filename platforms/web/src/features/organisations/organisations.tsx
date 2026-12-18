import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useInfiniteQuery, useMutation } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useRouter } from "@tanstack/react-router";
import {
  AdministratorState,
  type Organisation,
  OrganisationService,
} from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { useEffect } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EmptyState } from "../../ui/EmptyState";
import { Link } from "../../ui/Link";
import { Page } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { Table } from "../../ui/Table";
import { setNewLink } from "./newLink";

const dayFormat = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long" });

export function OrganisationsPage() {
  const { t } = useLingui();
  const router = useRouter();
  const list = useInfiniteQuery(
    OrganisationService.method.listOrganisations,
    { pageToken: "" },
    {
      pageParamKey: "pageToken",
      getNextPageParam: (last) => last.nextPageToken || undefined,
    },
  );
  const createInviteLink = useMutation(OrganisationService.method.createInviteLink);

  // The list shows every organisation, so it reads every page of the API.
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = list;
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
  }, [hasNextPage, isFetchingNextPage, fetchNextPage]);

  const organisations = list.data?.pages.flatMap((page) => page.organisations) ?? [];
  const create = (
    <Button onPress={() => router.history.push("/admin/organisations/new")}>
      {t`Create organisation`}
    </Button>
  );

  async function newLink(organisation: Organisation) {
    const response = await createInviteLink.mutateAsync({ organisationId: organisation.id });
    const link = response.inviteLink;
    if (link?.expireTime === undefined) return;
    setNewLink({
      slug: organisation.slug,
      url: link.url,
      email: link.email,
      expires: timestampDate(link.expireTime),
    });
    router.history.push(`/admin/organisations/${organisation.slug}`);
  }

  function status(organisation: Organisation): string {
    return organisation.administrators
      .map((administrator) =>
        administrator.state === AdministratorState.ACTIVE
          ? t`Active`
          : administrator.state === AdministratorState.INVITE_EXPIRED ||
              administrator.inviteExpireTime === undefined
            ? t`Invite expired`
            : t`Invite open until ${dayFormat.format(timestampDate(administrator.inviteExpireTime))}`,
      )
      .join("; ");
  }

  let content;
  if (list.isPending || hasNextPage) {
    content = list.error === null ? <Progress label={t`Loading`} /> : null;
  } else if (organisations.length === 0 && list.error === null) {
    content = (
      <EmptyState
        title={t`Create the first organisation`}
        text={t`An organisation holds its own projects, landscapes, and people.`}
        action={create}
      />
    );
  } else {
    content = (
      <Table
        label={t`Organisations`}
        columns={[
          {
            id: "name",
            header: t`Name`,
            share: 36,
            tone: "name",
            cell: (organisation) => (
              <Link variant="name" href={`/admin/organisations/${organisation.slug}`}>
                {organisation.name}
              </Link>
            ),
          },
          {
            id: "administrators",
            header: t`Administrators`,
            share: 36,
            tone: "secondary",
            cell: (organisation) =>
              organisation.administrators.map((administrator) => administrator.email).join(", "),
          },
          { id: "status", header: t`Status`, share: 21, cell: status },
        ]}
        rows={organisations}
        rowKey={(organisation) => organisation.id}
        action={(organisation) =>
          organisation.administrators.length > 0 &&
          organisation.administrators.every(
            (administrator) => administrator.state === AdministratorState.ACTIVE,
          ) ? null : (
            <Button
              variant="plain"
              onPress={() => void newLink(organisation).catch(() => undefined)}
            >
              {t`New link`}
            </Button>
          )
        }
      />
    );
  }

  return (
    <Page
      title={t`Organisations`}
      breadcrumbs={[{ label: t`Organisations` }]}
      action={organisations.length > 0 ? create : undefined}
      section="installation"
    >
      {list.error !== null || createInviteLink.error !== null ? (
        <Alert>{t`Something went wrong. Try again.`}</Alert>
      ) : null}
      {content}
    </Page>
  );
}
