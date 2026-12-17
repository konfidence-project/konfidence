import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useInfiniteQuery, useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import {
  type Superadmin,
  type SuperadminLink,
  SuperadminService,
} from "kden-api/konfidence/superadmin/v1alpha1/superadmin_service_pb";
import { useEffect, useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { LinkCard } from "../../ui/LinkCard";
import { Page } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { Table } from "../../ui/Table";

type Card = { title: string; url: string; expires: Date };

export function SuperadminsPage() {
  const { t } = useLingui();
  const session = useQuery(AuthService.method.getSession);
  const list = useInfiniteQuery(
    SuperadminService.method.listSuperadmins,
    { pageToken: "" },
    {
      pageParamKey: "pageToken",
      getNextPageParam: (last) => last.nextPageToken || undefined,
    },
  );
  const createSuperadminLink = useMutation(SuperadminService.method.createSuperadminLink);
  const createResetLink = useMutation(SuperadminService.method.createResetLink);
  // The card lives in the memory of the page only. A new link replaces it (web spec §9b, D-657).
  const [card, setCard] = useState<Card>();
  const [failed, setFailed] = useState(false);

  const { hasNextPage, isFetchingNextPage, fetchNextPage } = list;
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
  }, [hasNextPage, isFetchingNextPage, fetchNextPage]);

  const superadmins = list.data?.pages.flatMap((page) => page.superadmins) ?? [];
  const ownId = session.data?.session?.accountId;

  async function show(title: string, request: Promise<{ link?: SuperadminLink }>) {
    setFailed(false);
    try {
      const { link } = await request;
      if (link?.expireTime === undefined) return;
      setCard({ title, url: link.url, expires: timestampDate(link.expireTime) });
    } catch {
      setFailed(true);
    }
  }

  return (
    <Page
      title={t`Superadmins`}
      breadcrumbs={[{ label: t`Settings`, href: "/admin/settings" }, { label: t`Superadmins` }]}
      action={
        <Button
          onPress={() =>
            void show(t`Send this link to the new superadmin`, createSuperadminLink.mutateAsync({}))
          }
        >
          {t`Invite superadmin`}
        </Button>
      }
      section="settings"
    >
      {failed || list.error !== null ? <Alert>{t`Something went wrong. Try again.`}</Alert> : null}
      {card === undefined ? null : (
        <LinkCard title={card.title} expires={card.expires} url={card.url} />
      )}
      {list.isPending || hasNextPage || session.isPending ? (
        list.error === null ? (
          <Progress label={t`Loading`} />
        ) : null
      ) : (
        <Table
          label={t`Superadmins`}
          columns={[
            {
              id: "name",
              header: t`Name`,
              share: 36,
              tone: "name",
              cell: (row: Superadmin) => row.name,
            },
            {
              id: "email",
              header: t`E-mail address`,
              share: 36,
              tone: "secondary",
              cell: (row) => row.email,
            },
            {
              id: "status",
              header: t`Status`,
              share: 21,
              cell: (row) => (row.id === ownId ? t`You` : t`Active`),
            },
          ]}
          rows={superadmins}
          rowKey={(row) => row.id}
          action={(row) =>
            row.id === ownId ? null : (
              <Button
                variant="plain"
                onPress={() =>
                  void show(
                    t`Send this link to ${row.email}`,
                    createResetLink.mutateAsync({ superadminId: row.id }),
                  )
                }
              >
                {t`New passkey link`}
              </Button>
            )
          }
        />
      )}
    </Page>
  );
}
