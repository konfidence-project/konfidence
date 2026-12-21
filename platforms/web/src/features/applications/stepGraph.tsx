import { plural } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
import { useRef, useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { Card } from "../../ui/Card";
import { MultiSelect } from "../../ui/MultiSelect";
import { Progress } from "../../ui/Progress";
import { RingGraph } from "../../ui/RingGraph";
import { TextField } from "../../ui/TextField";
import { useAllLandscapeGroups, useAllLandscapes } from "./api";
import type { DraftRing } from "./draftBody";
import {
  addRing,
  closesCycle,
  edgesByIndex,
  hasUniqueNames,
  type IndexEdge,
  holdTargets,
  leftOver,
  pickedTargets,
  predecessors,
  removeRing,
  renameRing,
  setPredecessors,
  type Target,
} from "./graph";
import { countLandscapes } from "./targets";
import { useWizard, WizardStep } from "./wizard";

// Step 4 of the wizard (web spec §9l.4, frame A5). Every edit works with the keyboard alone: the
// rings are buttons, and the panel of the selected ring holds ordinary fields and selects.

const key = (target: Target) => `${target.kind}:${target.id}`;

function targetsOf(ring: DraftRing): Target[] {
  return [
    ...ring.groupIds.map((id): Target => ({ kind: "group", id })),
    ...ring.landscapeIds.map((id): Target => ({ kind: "landscape", id })),
  ];
}

export function StepGraph() {
  const { t } = useLingui();
  const wizard = useWizard();
  const groups = useAllLandscapeGroups();
  const landscapes = useAllLandscapes();
  // A ring is selected by its position, because its name changes with every key.
  const [selected, setSelected] = useState<number>();
  // The edges by position while two rings share a name, when names alone cannot tell them apart.
  const pendingEdges = useRef<IndexEdge[] | null>(null);

  if (groups.isError || landscapes.isError) {
    return (
      <WizardStep continueDisabled>
        <Alert>{t`The landscapes could not be loaded. Reload the page to try again.`}</Alert>
      </WizardStep>
    );
  }
  if (!groups.data || !landscapes.data) {
    return (
      <WizardStep continueDisabled>
        <Progress label={t`Loading`} />
      </WizardStep>
    );
  }
  const allGroups = groups.data;
  const allLandscapes = landscapes.data;
  const { draft, errors } = wizard;
  const { rings, edges } = draft.graph;

  const nameOf = (target: Target): string =>
    (target.kind === "group" ? allGroups : allLandscapes).find(({ id }) => id === target.id)
      ?.name ?? target.id;
  const count = (targets: Target[]) => countLandscapes(targets, allGroups, allLandscapes);

  const graphRings = rings.map((ring) => ({
    name: ring.name,
    landscapes: count(targetsOf(ring)),
    after: predecessors(draft.graph, ring.name),
  }));
  const inRings = rings.flatMap(targetsOf);
  const left = leftOver(draft);
  const ringsText = plural(rings.length, { one: "# ring holds", other: "# rings hold" });
  const heldText = plural(count(inRings), { one: "# landscape", other: "# landscapes" });
  const leftText = plural(left.length, {
    one: "# target is left over.",
    other: "# targets are left over.",
  });
  const line =
    left.length === 0
      ? t`${ringsText} ${heldText}. None is left over.`
      : t`${ringsText} ${heldText}. ${leftText}`;

  const ring = selected === undefined ? undefined : rings[selected];
  const ringIndex = ring ? (selected as number) : -1;

  // An error of a ring name shows at the field when the panel is open, and in the alert otherwise.
  const alerts = Object.entries(errors).filter(
    ([field]) =>
      field === "graph" ||
      /^rings\.\d+$/.test(field) ||
      (/^rings\.\d+\.name$/.test(field) && field !== `rings.${ringIndex}.name`),
  );

  return (
    <WizardStep nameOf={nameOf}>
      <Card
        title={t`Rings`}
        action={
          <Button
            variant="secondary"
            onPress={() => {
              const added = addRing(draft);
              if (added.name === "") return;
              wizard.edit(added.draft);
              setSelected(added.draft.graph.rings.length - 1);
            }}
          >
            {t`Add ring`}
          </Button>
        }
      >
        <p className="text-compact-regular text-text-secondary">{line}</p>
        <RingGraph
          rings={graphRings}
          selected={ring?.name}
          onSelect={(name) => setSelected(rings.findIndex((candidate) => candidate.name === name))}
        />
      </Card>
      {ring === undefined ? null : (
        <Card>
          <div role="group" aria-label={t`Ring ${ring.name}`} className="flex flex-col gap-4">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-heading-h3 text-text-primary">{t`Ring ${ring.name}`}</h2>
              <Button
                variant="plain"
                onPress={() => {
                  wizard.edit((current) => removeRing(current, ring.name));
                  setSelected(undefined);
                }}
              >
                {t`Remove ring`}
              </Button>
            </div>
            <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
              <TextField
                label={t`Name`}
                value={ring.name}
                error={errors[`rings.${ringIndex}.name`]}
                onChange={(name) => {
                  wizard.edit((current) => {
                    const known = pendingEdges.current;
                    const stillValid =
                      known !== null &&
                      JSON.stringify(
                        known.map((e) => ({
                          from: current.graph.rings[e.from]?.name,
                          to: current.graph.rings[e.to]?.name,
                        })),
                      ) === JSON.stringify(current.graph.edges);
                    const edgesNow = stillValid ? known : edgesByIndex(current.graph);
                    const next = renameRing(current, ringIndex, name, edgesNow);
                    pendingEdges.current = hasUniqueNames(next.graph.rings) ? null : edgesNow;
                    return next;
                  });
                }}
              />
              <MultiSelect
                label={t`Holds`}
                placeholder={t`Nothing`}
                options={pickedTargets(draft).map((target) => {
                  const name = nameOf(target);
                  const size = plural(count([target]), {
                    one: "# landscape",
                    other: "# landscapes",
                  });
                  return {
                    id: key(target),
                    label:
                      target.kind === "group"
                        ? t`Group ${name} · ${size}`
                        : t`Landscape ${name} · ${size}`,
                  };
                })}
                value={targetsOf(ring).map(key)}
                onChange={(ids) => {
                  const chosen = pickedTargets(draft).filter((target) => ids.includes(key(target)));
                  wizard.edit((current) => holdTargets(current, ring.name, chosen));
                }}
              />
              <MultiSelect
                label={t`Deploys after`}
                placeholder={t`Nothing`}
                options={rings
                  .filter((other) => other.name !== ring.name)
                  .map((other) => ({
                    id: other.name,
                    label: other.name,
                    isDisabled:
                      !predecessors(draft.graph, ring.name).includes(other.name) &&
                      closesCycle({ rings, edges }, other.name, ring.name),
                  }))}
                value={predecessors(draft.graph, ring.name)}
                onChange={(names) =>
                  wizard.edit((current) => setPredecessors(current, ring.name, names))
                }
              />
            </div>
          </div>
        </Card>
      )}
      {alerts.map(([field, text]) => (
        <Alert key={field}>{text}</Alert>
      ))}
    </WizardStep>
  );
}
