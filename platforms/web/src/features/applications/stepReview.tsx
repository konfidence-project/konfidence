import { plural } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
import type { ReactNode } from "react";
import { CredentialKind } from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { Card } from "../../ui/Card";
import { layoutRings } from "../../ui/ringLayout";
import { useAllCredentials, useAllLandscapeGroups, useAllLandscapes } from "./api";
import type { DraftBody, DraftSource } from "./draftBody";
import { pickedTargets, predecessors, startRings, type Target } from "./graph";
import { repositoryUrl } from "./rules";
import { countLandscapes } from "./targets";
import { useWizard, WizardStep } from "./wizard";

// Step 5 of the wizard (web spec §9l.5, frame A6). Four cards, each with an Edit that opens its step.

function Row(props: { label: string; children: ReactNode; mono?: boolean }) {
  return (
    <div className="flex gap-6">
      <dt className="w-28 shrink-0 text-compact-regular text-text-secondary">{props.label}</dt>
      <dd
        className={`min-w-0 break-words text-body-regular text-text-primary ${props.mono ? "font-mono text-mono-meta" : ""}`}
      >
        {props.children}
      </dd>
    </div>
  );
}

function shown(url: string): string {
  return repositoryUrl(url).replace(/^https?:\/\//, "");
}

// The rings in rollout order: by column of the drawing, and in the order of the draft within one.
function rolloutOrder(graph: DraftBody["graph"]): string[] {
  const { rings } = layoutRings(
    graph.rings.map((ring) => ({ name: ring.name, after: predecessors(graph, ring.name) })),
  );
  return rings
    .map((placed, index) => ({ placed, index }))
    .sort((a, b) => a.placed.column - b.placed.column || a.index - b.index)
    .map(({ placed }) => placed.name);
}

export function StepReview() {
  const { t } = useLingui();
  const wizard = useWizard();
  const groups = useAllLandscapeGroups();
  const landscapes = useAllLandscapes();
  const credentials = useAllCredentials();
  const { draft } = wizard;

  const allGroups = groups.data ?? [];
  const allLandscapes = landscapes.data ?? [];
  const nameOf = (target: Target): string =>
    (target.kind === "group" ? allGroups : allLandscapes).find(({ id }) => id === target.id)
      ?.name ?? target.id;

  const edit = (card: string, step: number) => (
    <Button variant="plain" aria-label={t`Edit ${card}`} onPress={() => wizard.goTo(step)}>
      {t`Edit`}
    </Button>
  );

  const credentialLabel = (id: string): string => {
    if (id === "") return t`Public repository`;
    const found = credentials.data?.find((credential) => credential.id === id);
    if (!found) return id;
    const kind =
      found.kind === CredentialKind.GITHUB_APP
        ? t`GitHub App`
        : found.kind === CredentialKind.PERSONAL_ACCESS_TOKEN
          ? t`Personal Access Token`
          : t`SSH key`;
    return `${found.name} · ${kind}`;
  };
  const credentialIds = [...new Set(draft.sources.map((source) => source.credentialId))];

  const sourceLine = (source: DraftSource): string => {
    const ref =
      source.ref.kind === "BRANCH" ? t`branch ${source.ref.value}` : t`tag ${source.ref.value}`;
    const files =
      source.role === "CHART"
        ? source.paths.join(", ")
        : plural(source.paths.length, { one: "# file", other: "# files" });
    return [shown(source.url), ref, files].filter((part) => part !== "").join(" · ");
  };

  const targets = pickedTargets(draft);
  const pickedGroups = targets.filter((target) => target.kind === "group");
  const pickedSingles = targets.filter((target) => target.kind === "landscape");
  const total = countLandscapes(targets, allGroups, allLandscapes);

  const { rings, edges } = draft.graph;
  const starts = startRings(draft.graph);
  const ends = rings
    .map((ring) => ring.name)
    .filter((name) => !edges.some((edge) => edge.from === name));
  const order = rolloutOrder(draft.graph);
  const ringsText = [
    plural(rings.length, { one: "# ring", other: "# rings" }),
    plural(edges.length, { one: "# edge", other: "# edges" }),
  ].join(", ");
  const list = (names: string[]) =>
    new Intl.ListFormat("en", { type: "conjunction" }).format(names);
  const ringsLine =
    edges.length === 0 ? ringsText : t`${ringsText}, from ${list(starts)} to ${list(ends)}`;

  return (
    <WizardStep
      finish={
        <Button isDisabled={wizard.creating} onPress={() => void wizard.create(nameOf)}>
          {t`Create application`}
        </Button>
      }
    >
      <Card title={t`Application`} action={edit(t`Application`, 1)}>
        <dl className="flex flex-col gap-[7px]">
          <Row label={t`Name`}>{draft.application.name}</Row>
          <Row label={t`Description`}>{draft.application.description}</Row>
        </dl>
      </Card>
      <Card title={t`Sources`} action={edit(t`Sources`, 2)}>
        <dl className="flex flex-col gap-[7px]">
          {draft.sources.map((source, index) => {
            const rank = draft.sources
              .slice(0, index + 1)
              .filter((s) => s.role === "VALUES").length;
            const label = source.role === "CHART" ? t`Chart` : t`Values ${rank}`;
            return (
              <Row key={index} label={label} mono>
                {sourceLine(source)}
              </Row>
            );
          })}
          <Row label={t`Credential`}>{credentialIds.map(credentialLabel).join(", ")}</Row>
        </dl>
      </Card>
      <Card title={t`Landscapes`} action={edit(t`Landscapes`, 3)}>
        <dl className="flex flex-col gap-[7px]">
          {pickedGroups.length === 0 ? null : (
            <Row label={t`Groups`}>{pickedGroups.map(nameOf).join(", ")}</Row>
          )}
          {pickedSingles.length === 0 ? null : (
            <Row label={t`Single landscapes`}>{pickedSingles.map(nameOf).join(", ")}</Row>
          )}
          <Row label={t`Total`}>{plural(total, { one: "# landscape", other: "# landscapes" })}</Row>
        </dl>
      </Card>
      <Card title={t`Rollout graph`} action={edit(t`Rollout graph`, 4)}>
        <dl className="flex flex-col gap-[7px]">
          <Row label={t`Rings`}>{ringsLine}</Row>
          <Row label={t`Order`}>
            <ol className="flex flex-wrap gap-x-2">
              {order.map((name, index) => (
                <li key={name}>
                  {name}
                  {index < order.length - 1 ? " →" : ""}
                </li>
              ))}
            </ol>
          </Row>
        </dl>
      </Card>
      {starts.length >= 2 ? (
        <Alert tone="warning">
          {t`${starts.length} rings start at the same time: ${list(starts)}`}
        </Alert>
      ) : null}
      <section className="flex flex-col gap-1 rounded-md bg-status-deploying-bg px-4 py-3 text-status-deploying-fg">
        <h2 className="text-compact-strong">{t`What happens next`}</h2>
        <p className="text-compact-regular">
          {t`Konfidence creates the application. Its rings stay unused until the first release.`}
        </p>
      </section>
      {wizard.createError === undefined ? null : <Alert>{wizard.createError}</Alert>}
    </WizardStep>
  );
}
