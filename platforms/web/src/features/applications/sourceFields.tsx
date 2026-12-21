import { useLingui } from "@lingui/react/macro";
import {
  CredentialKind,
  type Credential,
  type Repository,
  type ScanState,
} from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import { useEffect, useRef, useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { Card } from "../../ui/Card";
import { Segmented } from "../../ui/Segmented";
import { Select } from "../../ui/Select";
import { TextArea } from "../../ui/TextArea";
import { TextField } from "../../ui/TextField";
import { CredentialForm } from "./credentialForm";
import { emptyDraft, emptySource, type DraftSource } from "./draftBody";
import { checkSources, type Errors } from "./rules";
import { ScanCauseLine, ScanPill } from "./scanState";
import { knownRepository, stripUserinfo } from "./saveRepositories";

// The cards of step 2 and of the settings of the sources (web spec §9l.2, §9n). They take their
// value and a change function, and know neither the wizard nor the settings.

const publicOption = "public";
const newOption = "new";

export type SourceErrors = { url?: string; ref?: string; paths?: string };

// The errors of one source, from the fields of `rules.ts`.
export function sourceErrors(errors: Errors, index: number): SourceErrors {
  return {
    url: errors[`sources.${index}.url`],
    ref: errors[`sources.${index}.ref`],
    paths: errors[`sources.${index}.paths`],
  };
}

function hasError(errors: SourceErrors): boolean {
  return errors.url !== undefined || errors.ref !== undefined || errors.paths !== undefined;
}

type Shared = {
  credentials: Credential[];
  repositories: Repository[];
  // Reports whether the form "New credential" is open. The parent keeps `Continue` disabled then.
  onCreatingChange?: (creating: boolean) => void;
  // Called after a new credential is chosen, so the parent can save the draft at once.
  onCredentialCreated?: () => void;
};

export type SourceFieldsProps = Shared & {
  source: DraftSource;
  onChange: (source: DraftSource) => void;
  errors: SourceErrors;
};

function parseFiles(text: string): string[] {
  return text
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => line !== "");
}

// The text of the files stays as typed, so a new line does not vanish while a person types. A change
// of the paths from outside replaces it.
function FilesField(props: {
  paths: string[];
  onChange: (paths: string[]) => void;
  error: string | undefined;
}) {
  const { t } = useLingui();
  const [text, setText] = useState(props.paths.join("\n"));
  const shown =
    parseFiles(text).join("\n") === props.paths.join("\n") ? text : props.paths.join("\n");
  return (
    <TextArea
      label={t`Files`}
      value={shown}
      onChange={(next) => {
        setText(next);
        props.onChange(parseFiles(next));
      }}
      error={props.error}
      hint={t`One file per line. The last one wins.`}
      monospace
    />
  );
}

export function SourceFields(props: SourceFieldsProps) {
  const { t } = useLingui();
  const { source, onChange, credentials, repositories, errors } = props;
  const [creating, setCreating] = useState(false);
  const { onCreatingChange } = props;
  useEffect(() => {
    onCreatingChange?.(creating);
    return () => onCreatingChange?.(false);
  }, [creating, onCreatingChange]);
  // The credential the person chose themselves. A URL that names a known repository shows the stored
  // credential instead, and the choice comes back once the URL names no known repository.
  const own = useRef(source.credentialId);

  const known = knownRepository(repositories, source);
  const kindName = (kind: CredentialKind) => {
    switch (kind) {
      case CredentialKind.GITHUB_APP:
        return t`GitHub App`;
      case CredentialKind.PERSONAL_ACCESS_TOKEN:
        return t`Personal Access Token`;
      case CredentialKind.SSH_KEY:
        return t`SSH key`;
      default:
        return "";
    }
  };
  const options = [
    { id: publicOption, label: t`Public repository` },
    ...credentials.map((credential) => ({
      id: credential.id,
      label: `${credential.name} · ${kindName(credential.kind)}`,
    })),
    { id: newOption, label: t`New credential` },
  ];
  const chosen = creating
    ? newOption
    : source.credentialId === ""
      ? publicOption
      : source.credentialId;
  const isChart = source.role === "CHART";
  const refLabel = source.ref.kind === "BRANCH" ? t`Branch` : t`Tag pattern`;

  // A URL that names a repository of the project shows its stored credential (D-938).
  function changeUrl(typed: string) {
    const url = stripUserinfo(typed);
    const repository = knownRepository(repositories, { url, repositoryId: "" });
    onChange({
      ...source,
      url,
      repositoryId: repository?.id ?? "",
      credentialId: repository ? repository.credentialId : own.current,
    });
  }

  return (
    <div className="flex flex-col gap-4">
      {isChart ? (
        <Segmented
          label={t`Kind`}
          value="GIT"
          onChange={() => {}}
          options={[
            { id: "GIT", label: t`Git` },
            { id: "OCI", label: t`OCI`, isDisabled: true },
            { id: "HTTP", label: t`HTTP`, isDisabled: true },
          ]}
        />
      ) : null}
      <div className="grid grid-cols-1 gap-4 *:min-w-0 lg:grid-cols-2">
        <TextField
          label={t`Repository`}
          value={source.url}
          onChange={changeUrl}
          error={errors.url}
          autoComplete="off"
        />
        <Select
          label={t`Credential`}
          options={options}
          value={chosen}
          onChange={(id) => {
            if (id === newOption) {
              setCreating(true);
              return;
            }
            setCreating(false);
            own.current = id === publicOption ? "" : id;
            onChange({ ...source, credentialId: own.current });
          }}
        />
      </div>
      {creating ? (
        <CredentialForm
          onCreated={(credential) => {
            setCreating(false);
            own.current = credential.id;
            onChange({ ...source, credentialId: credential.id });
            props.onCredentialCreated?.();
          }}
          onCancel={() => setCreating(false)}
        />
      ) : null}
      {!creating && known && known.credentialId !== source.credentialId ? (
        <Alert tone="warning">
          {t`This changes the credential for every application that reads this repository.`}
        </Alert>
      ) : null}
      <Segmented
        label={t`Follows`}
        value={source.ref.kind}
        onChange={(id) =>
          onChange({ ...source, ref: { ...source.ref, kind: id as DraftSource["ref"]["kind"] } })
        }
        options={[
          { id: "BRANCH", label: t`Branch` },
          { id: "TAG_PATTERN", label: t`Tag pattern` },
        ]}
      />
      <div className="grid grid-cols-1 gap-4 *:min-w-0 lg:grid-cols-2">
        <TextField
          label={refLabel}
          value={source.ref.value}
          onChange={(value) => onChange({ ...source, ref: { ...source.ref, value } })}
          error={errors.ref}
          autoComplete="off"
        />
        {isChart ? (
          <TextField
            label={t`Chart path`}
            value={source.paths[0] ?? ""}
            onChange={(value) => onChange({ ...source, paths: value === "" ? [] : [value] })}
            error={errors.paths}
            autoComplete="off"
          />
        ) : null}
      </div>
      {isChart ? null : (
        <FilesField
          paths={source.paths}
          onChange={(paths) => onChange({ ...source, paths })}
          error={errors.paths}
        />
      )}
    </div>
  );
}

// The card "Chart source".
export function ChartSourceCard(props: SourceFieldsProps) {
  const { t } = useLingui();
  return (
    <Card title={t`Chart source`}>
      <SourceFields {...props} />
    </Card>
  );
}

function describeRef(source: DraftSource, branch: string, tagPattern: string): string {
  return `${source.ref.kind === "BRANCH" ? branch : tagPattern} ${source.ref.value}`;
}

// The card "Values sources". `sources` holds every source of the draft, and the card changes only
// the values sources in it. A later source wins (D-077), so a new one goes to the end.
export function ValuesSourcesCard(
  props: Shared & {
    sources: DraftSource[];
    onChange: (sources: DraftSource[]) => void;
    // The errors of the step, by field of `rules.ts`. A source that holds an error stays open.
    errors: Errors;
    // The stored scan state per repository; the wizard has none and passes nothing.
    scanStates?: { repositoryId: string; state: ScanState | undefined }[];
  },
) {
  const { t } = useLingui();
  const { sources, onChange, errors } = props;
  const [open, setOpen] = useState<number[]>([]);
  // The sources whose "Done" ran: they show their errors as the person types.
  const [checked, setChecked] = useState<number[]>([]);
  const [creating, setCreating] = useState<number[]>([]);
  const { onCreatingChange } = props;
  const scanOf = (repositoryId: string) =>
    repositoryId === ""
      ? undefined
      : props.scanStates?.find((entry) => entry.repositoryId === repositoryId)?.state;

  function reportCreating(index: number, flag: boolean) {
    setCreating((current) => {
      const next = flag ? [...new Set([...current, index])] : current.filter((i) => i !== index);
      return next.length === current.length && next.every((i) => current.includes(i))
        ? current
        : next;
    });
  }
  const anyCreating = creating.length > 0;
  useEffect(() => {
    onCreatingChange?.(anyCreating);
  }, [anyCreating, onCreatingChange]);

  const values = sources.flatMap((source, index) => (source.role === "VALUES" ? [index] : []));

  function replace(index: number, source: DraftSource) {
    onChange(sources.map((current, i) => (i === index ? source : current)));
  }

  function errorsOf(index: number): SourceErrors {
    const given = sourceErrors(errors, index);
    if (hasError(given)) return given;
    if (!checked.includes(index)) return {};
    return sourceErrors(checkSources({ ...emptyDraft(), sources }), index);
  }

  function remove(index: number) {
    const shift = (list: number[]) =>
      list.filter((i) => i !== index).map((i) => (i > index ? i - 1 : i));
    setOpen(shift);
    setChecked(shift);
    setCreating(shift);
    onChange(sources.filter((_, i) => i !== index));
  }

  return (
    <Card
      title={t`Values sources`}
      action={
        <Button
          variant="secondary"
          onPress={() => {
            setOpen((current) => [...current, sources.length]);
            onChange([...sources, emptySource("VALUES")]);
          }}
        >
          {t`Add values source`}
        </Button>
      }
    >
      {values.length === 0 ? null : (
        <div className="flex flex-col gap-3">
          {values.map((index, rank) => {
            const source = sources[index];
            const own = errorsOf(index);
            const isOpen = open.includes(index) || hasError(own);
            if (isOpen) {
              return (
                <div
                  key={index}
                  role="group"
                  aria-label={t`Values source ${rank + 1}`}
                  className="flex flex-col gap-4 rounded-md border border-border-default p-4"
                >
                  <SourceFields
                    source={source}
                    onChange={(next) => replace(index, next)}
                    credentials={props.credentials}
                    repositories={props.repositories}
                    errors={own}
                    onCreatingChange={(flag) => reportCreating(index, flag)}
                    onCredentialCreated={props.onCredentialCreated}
                  />
                  <div>
                    <Button
                      variant="secondary"
                      onPress={() => {
                        setChecked((current) => [...new Set([...current, index])]);
                        const found = sourceErrors(
                          checkSources({ ...emptyDraft(), sources }),
                          index,
                        );
                        if (!hasError(found))
                          setOpen((current) => current.filter((i) => i !== index));
                      }}
                    >
                      {t`Done`}
                    </Button>
                  </div>
                </div>
              );
            }
            return (
              <div
                key={index}
                className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-md border border-border-subtle p-3"
              >
                <div className="flex min-w-0 flex-1 basis-48 items-center gap-4">
                  <span className="text-compact-regular text-text-secondary">{rank + 1}</span>
                  <div className="flex min-w-0 flex-1 flex-col">
                    <span className="truncate font-mono text-mono-meta text-text-primary">
                      {source.url}
                    </span>
                    <span className="truncate text-meta-regular text-text-secondary">
                      {[describeRef(source, t`branch`, t`tag pattern`), ...source.paths].join(
                        " · ",
                      )}
                    </span>
                  </div>
                </div>
                <ScanPill state={scanOf(source.repositoryId)} />
                <div className="flex">
                  <Button variant="plain" onPress={() => setOpen((current) => [...current, index])}>
                    {t`Edit`}
                  </Button>
                  <Button variant="plain" onPress={() => remove(index)}>
                    {t`Remove`}
                  </Button>
                </div>
                <ScanCauseLine state={scanOf(source.repositoryId)} className="basis-full" />
              </div>
            );
          })}
        </div>
      )}
    </Card>
  );
}
