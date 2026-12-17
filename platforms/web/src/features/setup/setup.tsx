import { create } from "@bufbuild/protobuf";
import { createValidator } from "@bufbuild/protovalidate";
import { Code, ConnectError } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useForm } from "@tanstack/react-form";
import { useLocation, useNavigate } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import {
  BeginSetupRequestSchema,
  SetupErrorReason,
  SetupPhase,
  SetupService,
} from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import { useEffect, useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { Progress } from "../../ui/Progress";
import { TextField } from "../../ui/TextField";
import { createPasskey, passkeysSupported } from "./passkey";

type Outcome = "idle" | "creating" | "passkey-failed" | "invalid-link" | "set-up" | "error";

const validator = createValidator();

// Returns the names of the fields of BeginSetupRequest that break its rules.
function invalidFields(token: string, name: string, email: string): Set<string> {
  const result = validator.validate(
    BeginSetupRequestSchema,
    create(BeginSetupRequestSchema, { token, name, email }),
  );
  const fields = new Set<string>();
  if (result.kind === "invalid") {
    for (const violation of result.violations) {
      const first = violation.field.at(0);
      if (first?.kind === "field") fields.add(first.name);
    }
  }
  return fields;
}

// The reason of an error is the name of a SetupErrorReason in its ErrorInfo (public API spec §10).
function outcomeOf(err: unknown): Outcome {
  const connectError = ConnectError.from(err);
  const reason = connectError.findDetails(ErrorInfoSchema)[0]?.reason;
  if (reason === SetupErrorReason[SetupErrorReason.SETUP_CLOSED]) return "set-up";
  if (reason === SetupErrorReason[SetupErrorReason.SETUP_LINK_INVALID]) return "invalid-link";
  if (reason === SetupErrorReason[SetupErrorReason.SETUP_PASSKEY_INVALID]) return "passkey-failed";
  // not_found on any call means the installation is set up (setup spec §6).
  if (connectError.code === Code.NotFound) return "set-up";
  return "error";
}

export function SetupPage() {
  const { t } = useLingui();
  // The token comes from the fragment once and then lives in memory only. The router location
  // carries it, window.location never is read, and the token goes into request bodies and nowhere
  // else (web spec §9a, D-618).
  const fragment = useLocation({ select: (location) => location.hash.replace(/^#/, "") });
  const navigate = useNavigate();
  const [token, setToken] = useState(fragment);
  const state = useQuery(SetupService.method.getSetupState);
  const beginSetup = useMutation(SetupService.method.beginSetup);
  const finishSetup = useMutation(SetupService.method.finishSetup);
  const [outcome, setOutcome] = useState<Outcome>("idle");

  // A new link opened in this tab brings a new fragment and replaces the token and the outcome.
  // The replace drops the fragment and re-renders with an empty one, which must not clear the
  // token. The comparison runs while rendering, so no stale token shows for a frame.
  const [seenFragment, setSeenFragment] = useState(fragment);
  if (fragment !== seenFragment) {
    setSeenFragment(fragment);
    if (fragment !== "") {
      setToken(fragment);
      setOutcome("idle");
    }
  }
  useEffect(() => {
    if (fragment === "") return;
    void navigate({ to: "/setup", replace: true });
  }, [fragment, navigate]);

  const form = useForm({
    defaultValues: { name: "", email: "" },
    onSubmit: async ({ value }) => {
      if (invalidFields(token, value.name, value.email).has("token")) {
        setOutcome("invalid-link");
        return;
      }
      setOutcome("creating");
      try {
        const begun = await beginSetup.mutateAsync({ token, name: value.name, email: value.email });
        let responseJson: string;
        try {
          responseJson = await createPasskey(begun.creationOptionsJson);
        } catch {
          setOutcome("passkey-failed");
          return;
        }
        await finishSetup.mutateAsync({ token, responseJson });
        setOutcome("set-up");
      } catch (err) {
        setOutcome(outcomeOf(err));
      }
    },
  });

  const notice = t`Run konfidence superadmin invite on the server to print a new setup link.`;

  if (outcome === "set-up") {
    return <EntryLayout title={t`Konfidence is set up`} />;
  }
  if (state.isPending) {
    return (
      <EntryLayout title={t`Set up Konfidence`}>
        <Progress label={t`Loading`} />
      </EntryLayout>
    );
  }
  if (state.error !== null && outcomeOf(state.error) === "set-up") {
    return <EntryLayout title={t`Konfidence is set up`} />;
  }
  if (state.error !== null || state.data?.setupState?.phase !== SetupPhase.REQUIRED) {
    return (
      <EntryLayout title={t`Set up Konfidence`}>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void state.refetch()}>{t`Try again`}</Button>
      </EntryLayout>
    );
  }
  if (token === "") {
    return (
      <EntryLayout title={t`A setup link is needed`}>
        <p className="text-body-regular text-text-primary">{notice}</p>
      </EntryLayout>
    );
  }
  if (outcome === "invalid-link") {
    return (
      <EntryLayout title={t`This setup link does not work`}>
        <p className="text-body-regular text-text-primary">{t`The link is wrong, used, or expired.`}</p>
        <p className="text-body-regular text-text-primary">{notice}</p>
      </EntryLayout>
    );
  }
  if (!passkeysSupported()) {
    return (
      <EntryLayout title={t`Set up Konfidence`}>
        <Alert>{t`This browser cannot create a passkey. Open the setup link in a current browser.`}</Alert>
      </EntryLayout>
    );
  }

  const creating = outcome === "creating";
  return (
    <EntryLayout
      title={t`Set up Konfidence`}
      subtitle={t`Create the first superadmin with a passkey.`}
    >
      {outcome === "passkey-failed" && <Alert>{t`The passkey was not created`}</Alert>}
      {outcome === "error" && <Alert>{t`Something went wrong. Try again.`}</Alert>}
      <form
        className="flex flex-col gap-6"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void form.handleSubmit();
        }}
      >
        <div className="flex flex-col gap-4">
          <form.Field
            name="name"
            validators={{
              onChange: ({ value, fieldApi }) =>
                invalidFields(token, value, fieldApi.form.getFieldValue("email")).has("name")
                  ? t`Enter a name of up to 100 characters.`
                  : undefined,
            }}
          >
            {(field) => (
              <TextField
                label={t`Name`}
                autoComplete="name"
                value={field.state.value}
                onChange={field.handleChange}
                onBlur={field.handleBlur}
                error={field.state.meta.errors[0]}
                isDisabled={creating}
              />
            )}
          </form.Field>
          <form.Field
            name="email"
            validators={{
              onChange: ({ value, fieldApi }) =>
                invalidFields(token, fieldApi.form.getFieldValue("name"), value).has("email")
                  ? t`Enter a valid e-mail address.`
                  : undefined,
            }}
          >
            {(field) => (
              <TextField
                label={t`E-mail address`}
                type="email"
                autoComplete="email"
                value={field.state.value}
                onChange={field.handleChange}
                onBlur={field.handleBlur}
                error={field.state.meta.errors[0]}
                isDisabled={creating}
              />
            )}
          </form.Field>
        </div>
        <Button type="submit" isDisabled={creating}>
          {t`Create passkey`}
        </Button>
      </form>
    </EntryLayout>
  );
}
