import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useMutation } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useForm } from "@tanstack/react-form";
import { Role } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import {
  CreateInviteRequestSchema,
  MemberService,
} from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { useState } from "react";
import { Alert } from "../../ui/Alert";
import { invalidFields, reasonOf } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { Dialog } from "../../ui/Dialog";
import { RolePicker, type RoleOption } from "../../ui/RolePicker";
import { SudoCancelledError, useSudo } from "../../ui/sudo";
import { TextField } from "../../ui/TextField";
import { useAccess, useRoleOptions } from "./roles";

export type InviteResult =
  | { kind: "link"; url: string; email: string; expires: Date }
  // An existing member got the role on the project at once, without a link (D-796).
  | { kind: "binding" };

// The invite dialog of web spec §9f. An empty project is the organisation.
export function InviteDialog(props: {
  organisationId: string;
  projectId?: string;
  onClose: () => void;
  onInvited: (result: InviteResult) => void;
}) {
  const { t } = useLingui();
  const projectId = props.projectId ?? "";
  const scope = projectId === "" ? "organisation" : "project";
  const roles = useRoleOptions(props.organisationId);
  const access = useAccess(props.organisationId, projectId);
  const runSudo = useSudo();
  const createInvite = useMutation(MemberService.method.createInvite);
  // The address that the core named as a member or as a holder of the role, and the other failures.
  const [known, setKnown] = useState<{ email: string; text: string }>();
  const [failure, setFailure] = useState<string>();

  const form = useForm({
    defaultValues: { email: "", role: Role.UNSPECIFIED },
    onSubmit: async ({ value }) => {
      setFailure(undefined);
      setKnown(undefined);
      try {
        const response = await runSudo(() =>
          createInvite.mutateAsync({
            organisationId: props.organisationId,
            email: value.email,
            role: value.role,
            projectId,
          }),
        );
        const result = response.result;
        if (result.case === "inviteLink" && result.value.expireTime !== undefined) {
          props.onInvited({
            kind: "link",
            url: result.value.url,
            email: result.value.email,
            expires: timestampDate(result.value.expireTime),
          });
        } else {
          props.onInvited({ kind: "binding" });
        }
      } catch (err) {
        // A closed sudo dialog saves nothing and keeps the input (web spec §9h).
        if (err instanceof SudoCancelledError) return;
        const reason = reasonOf(err);
        if (reason === "MEMBER_ALREADY_MEMBER") {
          setKnown({ email: value.email, text: t`Already a member` });
        } else if (reason === "BINDING_EXISTS") {
          setKnown({ email: value.email, text: t`Already has a role on this project` });
        } else if (reason === "INVITE_NOT_ALLOWED") {
          setFailure(t`This organisation does not let project owners add people.`);
        } else {
          setFailure(t`Something went wrong. Try again.`);
        }
      }
    },
  });

  function problems(email: string, role: Role): Set<string> {
    return invalidFields(CreateInviteRequestSchema, {
      organisationId: props.organisationId,
      email,
      role,
      projectId,
    });
  }

  return (
    <Dialog title={t`Invite a person`} onClose={props.onClose}>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          void form.handleSubmit();
        }}
      >
        {failure === undefined ? null : <Alert>{failure}</Alert>}
        <form.Field
          name="email"
          validators={{
            onChange: ({ value, fieldApi }) =>
              problems(value, fieldApi.form.getFieldValue("role")).has("email")
                ? t`Enter a valid e-mail address.`
                : undefined,
          }}
        >
          {(field) => (
            <TextField
              label={t`E-mail address`}
              type="email"
              autoComplete="off"
              autoFocus
              value={field.state.value}
              onChange={field.handleChange}
              onBlur={field.handleBlur}
              error={known?.email === field.state.value ? known.text : field.state.meta.errors[0]}
            />
          )}
        </form.Field>
        <form.Field
          name="role"
          validators={{
            onChange: ({ value }) => (value === Role.UNSPECIFIED ? t`Pick a role.` : undefined),
          }}
        >
          {(field) => (
            <div className="flex flex-col gap-1">
              <RolePicker
                roles={roles ?? []}
                scope={scope}
                held={access.data?.permissions ?? []}
                value={field.state.value === Role.UNSPECIFIED ? undefined : field.state.value}
                onChange={field.handleChange}
              />
              {field.state.meta.errors[0] === undefined || !field.state.meta.isTouched ? null : (
                <span className="text-meta-regular text-status-error-fg">
                  {field.state.meta.errors[0]}
                </span>
              )}
            </div>
          )}
        </form.Field>
        <div className="flex justify-end gap-2">
          <Button variant="plain" onPress={props.onClose}>
            {t`Cancel`}
          </Button>
          <Button type="submit" isDisabled={createInvite.isPending}>
            {t`Invite`}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

// Changes one role in place. The caller owns the call, so it can send it through sudo mode.
export function ChangeRoleDialog(props: {
  title: string;
  scope: "organisation" | "project";
  roles: RoleOption<Role>[];
  held: string[];
  current: Role;
  onClose: () => void;
  onSave: (role: Role) => Promise<void>;
}) {
  const { t } = useLingui();
  const [role, setRole] = useState<Role>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<string>();

  async function save() {
    if (role === undefined) return;
    setBusy(true);
    setFailed(undefined);
    try {
      await props.onSave(role);
    } catch (err) {
      if (!(err instanceof SudoCancelledError)) {
        setFailed(
          reasonOf(err) === "LAST_ADMINISTRATOR"
            ? t`The organisation needs at least one Administrator.`
            : t`Something went wrong. Try again.`,
        );
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog title={props.title} onClose={props.onClose}>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        {failed === undefined ? null : <Alert>{failed}</Alert>}
        <RolePicker
          roles={props.roles}
          scope={props.scope}
          held={props.held}
          value={role ?? props.current}
          onChange={setRole}
        />
        <div className="flex justify-end gap-2">
          <Button variant="plain" onPress={props.onClose}>
            {t`Cancel`}
          </Button>
          <Button type="submit" isDisabled={busy || role === undefined || role === props.current}>
            {t`Change role`}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
