import { useLingui } from "@lingui/react/macro";
import { TextField } from "../../ui/TextField";
import { useWizard, WizardStep } from "./wizard";

// Step 1 of the wizard (web spec §9l, frame A1): the name and the description.
export function StepApplication() {
  const { t } = useLingui();
  const wizard = useWizard();
  const { application } = wizard.draft;

  return (
    <WizardStep>
      <div className="flex max-w-2xl flex-col gap-4">
        <TextField
          label={t`Name`}
          value={application.name}
          onChange={(name) =>
            wizard.edit((draft) => ({ ...draft, application: { ...draft.application, name } }))
          }
          error={wizard.errors.name}
          autoComplete="off"
          autoFocus
        />
        <TextField
          label={t`Description (optional)`}
          value={application.description}
          onChange={(description) =>
            wizard.edit((draft) => ({
              ...draft,
              application: { ...draft.application, description },
            }))
          }
          error={wizard.errors.description}
          autoComplete="off"
        />
      </div>
    </WizardStep>
  );
}
