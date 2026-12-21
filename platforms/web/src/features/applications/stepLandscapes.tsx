import { plural } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
import { useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { Card } from "../../ui/Card";
import { CheckList } from "../../ui/CheckList";
import { Dialog } from "../../ui/Dialog";
import { EmptyState } from "../../ui/EmptyState";
import { Icon } from "../../ui/Icon";
import { useShell } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { TextField } from "../../ui/TextField";
import { useAllLandscapeGroups, useAllLandscapes } from "./api";
import { dropTarget, pickedTargets, pickTarget, type Target } from "./graph";
import { countLandscapes, filterTargets } from "./targets";
import { useWizard, WizardStep } from "./wizard";

// Step 3 of the wizard (web spec §9l.3, frame A4). Picking a target changes the rings at once.

function pairs(labels: Record<string, string>): string {
  return Object.entries(labels)
    .map(([key, value]) => `${key}=${value}`)
    .join(", ");
}

export function StepLandscapes() {
  const { t } = useLingui();
  const wizard = useWizard();
  const shell = useShell();
  const groups = useAllLandscapeGroups();
  const landscapes = useAllLandscapes();
  const [filter, setFilter] = useState("");
  const [adding, setAdding] = useState(false);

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

  const organisation = shell.organisations.find((candidate) => candidate.isCurrent)?.name ?? "";
  if (allGroups.length === 0 && allLandscapes.length === 0) {
    return (
      <WizardStep continueDisabled>
        <EmptyState
          title={t`No landscapes yet`}
          text={t`An Administrator of ${organisation} adds them.`}
        />
      </WizardStep>
    );
  }

  const picked = pickedTargets(wizard.draft);
  const pickedGroups = picked.filter((target) => target.kind === "group").map(({ id }) => id);
  const pickedLandscapes = picked.filter((target) => target.kind === "landscape");
  const nameOf = (target: Target): string =>
    (target.kind === "group" ? allGroups : allLandscapes).find(({ id }) => id === target.id)
      ?.name ?? target.id;

  const matching = filterTargets(filter);
  const items = allGroups.filter(matching).map((group) => {
    const count = countLandscapes([{ kind: "group", id: group.id }], allGroups, allLandscapes);
    return {
      id: group.id,
      name: group.name,
      detail: `${plural(count, { one: "# landscape", other: "# landscapes" })} · ${pairs(group.selector)}`,
      trailing: t`open deploy`,
    };
  });

  function changeGroups(ids: string[]) {
    const added = ids.filter((id) => !pickedGroups.includes(id));
    const removed = pickedGroups.filter((id) => !ids.includes(id));
    wizard.edit((draft) => {
      let next = draft;
      for (const id of removed) next = dropTarget(next, { kind: "group", id });
      for (const id of added) {
        const name = allGroups.find((group) => group.id === id)?.name ?? id;
        next = pickTarget(next, { kind: "group", id }, name);
      }
      return next;
    });
  }

  const groupCount = pickedGroups.length;
  const singleCount = pickedLandscapes.length;
  const total = countLandscapes(picked, allGroups, allLandscapes);
  const summary = [
    plural(groupCount, { one: "# group", other: "# groups" }),
    plural(singleCount, { one: "# single landscape", other: "# single landscapes" }),
    plural(total, { one: "# landscape", other: "# landscapes" }),
  ].join(" · ");

  return (
    <WizardStep nameOf={nameOf}>
      <TextField
        label={t`Filter`}
        placeholder={t`Name or label`}
        value={filter}
        onChange={setFilter}
      />
      <Card>
        <CheckList
          label={t`Landscape groups`}
          items={items}
          value={pickedGroups}
          onChange={changeGroups}
        />
      </Card>
      <Card
        title={t`Single landscapes`}
        action={
          <Button variant="secondary" onPress={() => setAdding(true)}>
            {t`Add landscape`}
          </Button>
        }
      >
        {pickedLandscapes.length === 0 ? (
          <p className="-mt-3 text-compact-regular text-text-secondary">{t`None`}</p>
        ) : (
          <ul className="flex flex-col gap-2">
            {pickedLandscapes.map((target) => (
              <li key={target.id} className="flex items-center justify-between gap-3">
                <span className="text-compact-strong text-text-primary">{nameOf(target)}</span>
                <Button
                  variant="plain"
                  aria-label={t`Remove ${nameOf(target)}`}
                  onPress={() => wizard.edit((draft) => dropTarget(draft, target))}
                >
                  {t`Remove`}
                </Button>
              </li>
            ))}
          </ul>
        )}
      </Card>
      <p
        role="status"
        className="flex items-center gap-2 rounded-md bg-status-healthy-bg px-4 py-3 text-compact-regular text-status-healthy-fg"
      >
        <Icon name="check" className="size-4 shrink-0" />
        {summary}
      </p>
      {wizard.errors.landscapes === undefined ? null : <Alert>{wizard.errors.landscapes}</Alert>}
      {adding ? (
        <AddLandscape
          landscapes={allLandscapes}
          taken={pickedLandscapes.map(({ id }) => id)}
          onClose={() => setAdding(false)}
          onAdd={(ids) => {
            wizard.edit((draft) =>
              ids.reduce((next, id) => {
                const name = allLandscapes.find((landscape) => landscape.id === id)?.name ?? id;
                return pickTarget(next, { kind: "landscape", id }, name);
              }, draft),
            );
            setAdding(false);
          }}
        />
      ) : null}
    </WizardStep>
  );
}

function AddLandscape(props: {
  landscapes: { id: string; name: string; labels: Record<string, string> }[];
  taken: string[];
  onClose: () => void;
  onAdd: (ids: string[]) => void;
}) {
  const { t } = useLingui();
  const [search, setSearch] = useState("");
  const [chosen, setChosen] = useState<string[]>([]);
  const matching = filterTargets(search);
  const items = props.landscapes
    .filter((landscape) => !props.taken.includes(landscape.id) && matching(landscape))
    .map((landscape) => ({
      id: landscape.id,
      name: landscape.name,
      detail: pairs(landscape.labels),
    }));
  return (
    <Dialog title={t`Add landscape`} onClose={props.onClose}>
      <TextField label={t`Search`} value={search} onChange={setSearch} autoFocus />
      <CheckList label={t`Landscapes`} items={items} value={chosen} onChange={setChosen} />
      <div className="flex justify-end gap-2">
        <Button variant="secondary" onPress={props.onClose}>
          {t`Cancel`}
        </Button>
        <Button isDisabled={chosen.length === 0} onPress={() => props.onAdd(chosen)}>
          {t`Add`}
        </Button>
      </div>
    </Dialog>
  );
}
