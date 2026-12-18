import { useLingui } from "@lingui/react/macro";
import { useId } from "react";

export type RoleOption<V extends string | number> = {
  value: V;
  name: string;
  permissions: string[];
  organisationOnly: boolean;
};

// Shows every role in the order given. A role the person cannot grant stays visible, disabled, with its reason
// (web spec §9g).
export function RolePicker<V extends string | number>(props: {
  roles: RoleOption<V>[];
  scope: "organisation" | "project";
  // The permissions the person holds on the scope.
  held: string[];
  value: V | undefined;
  onChange: (value: V) => void;
  isDisabled?: boolean;
}) {
  const { t } = useLingui();

  function reasonFor(role: RoleOption<V>): string | undefined {
    if (role.organisationOnly && props.scope === "project") {
      return t`Administrator exists only on the organisation.`;
    }
    if (!role.permissions.every((permission) => props.held.includes(permission))) {
      return t`You can grant only roles whose permissions you hold.`;
    }
    return undefined;
  }

  const groupId = useId();

  return (
    <div role="radiogroup" aria-labelledby={`${groupId}-label`} className="flex flex-col gap-2">
      <span id={`${groupId}-label`} className="text-compact-strong text-text-primary">
        {t`Role`}
      </span>
      {props.roles.map((role) => {
        const reason = reasonFor(role);
        const id = `${groupId}-${String(role.value)}`;
        const disabled = reason !== undefined || props.isDisabled;
        return (
          <div key={String(role.value)} className="flex items-start gap-2">
            <input
              type="radio"
              id={id}
              name={groupId}
              checked={props.value === role.value}
              disabled={disabled}
              aria-describedby={reason ? `${id}-reason` : undefined}
              onChange={() => props.onChange(role.value)}
              className="mt-1 accent-accent-primary"
            />
            <div className="flex flex-col gap-0.5">
              <label
                htmlFor={id}
                className={`text-body-regular ${disabled ? "text-text-disabled" : "text-text-primary"}`}
              >
                {role.name}
              </label>
              {reason && (
                <span id={`${id}-reason`} className="text-meta-regular text-text-secondary">
                  {reason}
                </span>
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}
