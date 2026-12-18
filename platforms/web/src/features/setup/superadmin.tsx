import type { DescMessage, MessageInitShape } from "@bufbuild/protobuf";
import { useLingui } from "@lingui/react/macro";
import { useForm } from "@tanstack/react-form";
import { useNavigate } from "@tanstack/react-router";
import { type ReactNode, useState } from "react";
import { Alert } from "../../ui/Alert";
import { invalidFields, isNotFound, reasonOf } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { createPasskey, passkeysSupported } from "../../ui/passkey";
import { TextField } from "../../ui/TextField";

export function DeadLink() {
  const { t } = useLingui();
  return (
    <EntryLayout
      title={t`This link does not work`}
      subtitle={t`The link is wrong, used, or expired. Ask another superadmin for a new one, or run konfidence superadmin reset on the server.`}
    />
  );
}

type Outcome =
  "idle" | "creating" | "passkey-failed" | "invalid-link" | "closed" | "email-taken" | "error";

// The name and e-mail form that creates a superadmin with a passkey, for the first setup and for
// the invite of a further one (web spec §9a). The parent keys it by token, so a new link starts
// a new form.
export function AccountForm<Desc extends DescMessage>(props: {
  token: string;
  isCurrent: (sent: string) => boolean;
  subtitle: string;
  schema: Desc;
  reasons: { linkInvalid: string; passkeyInvalid: string };
  invalidLink: ReactNode;
  closed: ReactNode;
  begin: (name: string, email: string) => Promise<string>;
  finish: (responseJson: string) => Promise<unknown>;
}) {
  const { t } = useLingui();
  const navigate = useNavigate();
  const [outcome, setOutcome] = useState<Outcome>("idle");
  const [takenEmail, setTakenEmail] = useState<string>();
  const { token, isCurrent, schema, reasons } = props;

  function check(name: string, email: string): Set<string> {
    return invalidFields(schema, { token, name, email } as unknown as MessageInitShape<Desc>);
  }

  const form = useForm({
    defaultValues: { name: "", email: "" },
    onSubmit: async ({ value }) => {
      if (check(value.name, value.email).has("token")) {
        setOutcome("invalid-link");
        return;
      }
      setOutcome("creating");
      try {
        const creationOptionsJson = await props.begin(value.name, value.email);
        if (!isCurrent(token)) return;
        let responseJson: string;
        try {
          responseJson = await createPasskey(creationOptionsJson);
        } catch {
          if (isCurrent(token)) setOutcome("passkey-failed");
          return;
        }
        await props.finish(responseJson);
        if (!isCurrent(token)) return;
        // The core has logged the person in (D-632).
        await navigate({ to: "/admin/organisations" });
      } catch (err) {
        if (!isCurrent(token)) return;
        const reason = reasonOf(err);
        if (reason === "SETUP_CLOSED" || isNotFound(err)) setOutcome("closed");
        else if (reason === reasons.linkInvalid) setOutcome("invalid-link");
        else if (reason === reasons.passkeyInvalid) setOutcome("passkey-failed");
        else if (reason === "EMAIL_TAKEN") {
          setTakenEmail(value.email);
          setOutcome("email-taken");
        } else setOutcome("error");
      }
    },
  });

  if (outcome === "closed") return <>{props.closed}</>;
  if (outcome === "invalid-link") return <>{props.invalidLink}</>;
  if (!passkeysSupported()) {
    return (
      <EntryLayout title={t`Set up Konfidence`}>
        <Alert>{t`This browser cannot create a passkey. Open the setup link in a current browser.`}</Alert>
      </EntryLayout>
    );
  }

  const creating = outcome === "creating";
  return (
    <EntryLayout title={t`Set up Konfidence`} subtitle={props.subtitle}>
      {outcome === "passkey-failed" && <Alert>{t`The passkey was not created. Try again.`}</Alert>}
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
                check(value, fieldApi.form.getFieldValue("email")).has("name")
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
                check(fieldApi.form.getFieldValue("name"), value).has("email")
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
                error={
                  takenEmail !== undefined && field.state.value === takenEmail
                    ? t`A superadmin with this address exists.`
                    : field.state.meta.errors[0]
                }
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
