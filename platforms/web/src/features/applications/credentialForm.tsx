import { createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import {
  CreateCredentialRequestSchema,
  CredentialKind,
  RepositoryService,
  type Credential,
} from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import { useRef, useState } from "react";
import { Alert } from "../../ui/Alert";
import { reasonOf, violations } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { RadioList } from "../../ui/RadioList";
import { TextArea } from "../../ui/TextArea";
import { TextField } from "../../ui/TextField";
import { useCurrentProject } from "../session/session";
import { invalidateCredentials } from "./api";

// The form "New credential" of frame A3 (web spec §9l.2). It creates the credential at once. The
// secret lives in the state of this form only: it never reaches the draft, a path, a storage, or a
// log, and the form forgets it when it closes (D-837).

type Kind = "GITHUB_APP" | "PERSONAL_ACCESS_TOKEN" | "SSH_KEY";

const kinds: Record<Kind, CredentialKind> = {
  GITHUB_APP: CredentialKind.GITHUB_APP,
  PERSONAL_ACCESS_TOKEN: CredentialKind.PERSONAL_ACCESS_TOKEN,
  SSH_KEY: CredentialKind.SSH_KEY,
};

type FormErrors = { name?: string; appId?: string; installationId?: string; secret?: string };

// The schema cannot know the project, so its check uses IDs of the right form.
const placeholder = (prefix: string) => `${prefix}_${"0".repeat(26)}`;

const idForm = /^[0-9]{1,18}$/;

export function CredentialForm(props: {
  // Called once with the stored credential. The parent closes the form and chooses it.
  onCreated: (credential: Credential) => void;
  onCancel: () => void;
}) {
  const { t } = useLingui();
  const transport = useTransport();
  const queryClient = useQueryClient();
  const { project } = useCurrentProject();
  const [kind, setKind] = useState<Kind>("GITHUB_APP");
  const [name, setName] = useState("");
  const [appId, setAppId] = useState("");
  const [installationId, setInstallationId] = useState("");
  const [secret, setSecret] = useState("");
  const [errors, setErrors] = useState<FormErrors>({});
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);
  // A retry of the same input keeps its request ID, so the core creates one credential (D-541).
  const attempt = useRef<{ input: string; requestId: string }>(undefined);

  const isApp = kind === "GITHUB_APP";
  const secretLabel = kind === "PERSONAL_ACCESS_TOKEN" ? t`Token` : t`Private key`;

  function check(): FormErrors {
    const found: FormErrors = {};
    if (isApp) {
      if (!idForm.test(appId.trim())) found.appId = t`Enter the App ID of the GitHub App.`;
      if (!idForm.test(installationId.trim())) {
        found.installationId = t`Enter the installation ID of the GitHub App.`;
      }
    }
    const ids = isApp && !found.appId && !found.installationId;
    for (const violation of violations(CreateCredentialRequestSchema, {
      organisationId: placeholder("org"),
      projectId: placeholder("prj"),
      requestId: crypto.randomUUID(),
      secret,
      credential: {
        name: name.trim(),
        kind: kinds[kind],
        githubAppId: ids ? BigInt(appId.trim()) : 0n,
        githubInstallationId: ids ? BigInt(installationId.trim()) : 0n,
      },
    })) {
      if (violation.path === "credential.name") {
        found.name = t`Enter a name of 1 to 63 characters.`;
      } else if (violation.path === "secret") {
        found.secret =
          secret === ""
            ? kind === "PERSONAL_ACCESS_TOKEN"
              ? t`Enter the token.`
              : t`Enter the private key.`
            : t`Use at most 8192 bytes.`;
      }
    }
    return found;
  }

  async function create() {
    const found = check();
    setErrors(found);
    setFailed(false);
    if (Object.keys(found).length > 0) return;
    const credential = {
      name: name.trim(),
      kind: kinds[kind],
      githubAppId: isApp ? BigInt(appId.trim()) : 0n,
      githubInstallationId: isApp ? BigInt(installationId.trim()) : 0n,
    };
    const input = JSON.stringify([
      credential.name,
      credential.kind,
      String(credential.githubAppId),
      String(credential.githubInstallationId),
      secret,
    ]);
    if (attempt.current?.input !== input) {
      attempt.current = { input, requestId: crypto.randomUUID() };
    }
    setBusy(true);
    try {
      const response = await createClient(RepositoryService, transport).createCredential({
        organisationId: project.organisationId,
        projectId: project.id,
        credential,
        secret,
        requestId: attempt.current.requestId,
      });
      if (!response.credential) throw new Error("the core created no credential");
      // The list holds the new credential before the field chooses it.
      await invalidateCredentials(queryClient);
      attempt.current = undefined;
      setSecret("");
      props.onCreated(response.credential);
    } catch (err) {
      const reason = reasonOf(err);
      if (reason === "CREDENTIAL_NAME_TAKEN") {
        setErrors({ name: t`This name is taken` });
      } else if (reason === "INVALID_REQUEST") {
        setErrors({ secret: t`This secret does not fit the kind` });
      } else {
        setFailed(true);
      }
    } finally {
      setBusy(false);
    }
  }

  function cancel() {
    setSecret("");
    attempt.current = undefined;
    props.onCancel();
  }

  return (
    <div
      role="group"
      aria-label={t`New credential`}
      className="flex flex-col gap-4 rounded-lg border border-border-subtle bg-surface-subtle p-4"
    >
      <h3 className="text-body-strong text-text-primary">{t`New credential`}</h3>
      {failed ? <Alert>{t`The credential was not created. Try again.`}</Alert> : null}
      <RadioList
        label={t`Kind of credential`}
        value={kind}
        onChange={(id) => {
          setKind(id as Kind);
          setSecret("");
          setErrors({});
        }}
        options={[
          {
            id: "GITHUB_APP",
            label: t`GitHub App`,
            description: t`Installed on the GitHub organisation. Reads every repository it may see.`,
          },
          {
            id: "PERSONAL_ACCESS_TOKEN",
            label: t`Personal Access Token`,
            description: t`A fine-grained token with read access to the repository.`,
          },
          {
            id: "SSH_KEY",
            label: t`SSH key`,
            description: t`A deploy key of one repository. Konfidence ships the host keys of GitHub.`,
          },
        ]}
      />
      <TextField label={t`Name`} value={name} onChange={setName} error={errors.name} />
      {isApp ? (
        <div className="grid grid-cols-1 gap-4 *:min-w-0 lg:grid-cols-2">
          <TextField
            label={t`App ID`}
            value={appId}
            onChange={setAppId}
            error={errors.appId}
            autoComplete="off"
          />
          <TextField
            label={t`Installation ID`}
            value={installationId}
            onChange={setInstallationId}
            error={errors.installationId}
            autoComplete="off"
          />
        </div>
      ) : null}
      {kind === "PERSONAL_ACCESS_TOKEN" ? (
        <TextField
          label={secretLabel}
          value={secret}
          onChange={setSecret}
          error={errors.secret}
          autoComplete="off"
          spellCheck={false}
          monospace
        />
      ) : (
        <TextArea
          label={secretLabel}
          value={secret}
          onChange={setSecret}
          error={errors.secret}
          rows={6}
          autoComplete="off"
          spellCheck={false}
          monospace
        />
      )}
      <div className="flex items-center gap-3">
        <Button isDisabled={busy} onPress={() => void create()}>
          {t`Create credential`}
        </Button>
        <Button variant="plain" isDisabled={busy} onPress={cancel}>
          {t`Cancel`}
        </Button>
      </div>
    </div>
  );
}
