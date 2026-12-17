import { create } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { createValidator } from "@bufbuild/protovalidate";
import { ConnectError } from "@connectrpc/connect";
import { useMutation } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useForm } from "@tanstack/react-form";
import { useRouter } from "@tanstack/react-router";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";
import {
  CreateOrganisationRequestSchema,
  OrganisationErrorReason,
  OrganisationService,
} from "kden-api/konfidence/organisation/v1alpha1/organisation_service_pb";
import { useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { Link } from "../../ui/Link";
import { Page } from "../../ui/Page";
import { TextField } from "../../ui/TextField";
import { setNewLink } from "./newLink";

const validator = createValidator();

// Returns the names of the fields of CreateOrganisationRequest that break its rules.
function invalidFields(name: string, slug: string, administratorEmail: string): Set<string> {
  const result = validator.validate(
    CreateOrganisationRequestSchema,
    create(CreateOrganisationRequestSchema, { name, slug, administratorEmail }),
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

// A slug has 3 to 63 characters of lowercase letters, digits, and inner hyphens (organisation spec §5).
function suggestSlug(name: string): string {
  return name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+/, "")
    .slice(0, 63)
    .replace(/-+$/, "");
}

export function CreateOrganisationPage() {
  const { t } = useLingui();
  const router = useRouter();
  const createOrganisation = useMutation(OrganisationService.method.createOrganisation);
  // The slug follows the name until the person edits the slug.
  const [slugEdited, setSlugEdited] = useState(false);
  const [unavailableSlug, setUnavailableSlug] = useState<string>();
  const [failed, setFailed] = useState(false);

  const form = useForm({
    defaultValues: { name: "", slug: "", email: "" },
    onSubmit: async ({ value }) => {
      setFailed(false);
      try {
        const response = await createOrganisation.mutateAsync({
          name: value.name,
          slug: value.slug,
          administratorEmail: value.email,
        });
        const link = response.inviteLink;
        const slug = response.organisation?.slug ?? value.slug;
        if (link?.expireTime !== undefined) {
          setNewLink({
            slug,
            url: link.url,
            email: link.email,
            expires: timestampDate(link.expireTime),
          });
        }
        router.history.push(`/admin/organisations/${slug}`);
      } catch (err) {
        const reason = ConnectError.from(err).findDetails(ErrorInfoSchema)[0]?.reason;
        if (reason === OrganisationErrorReason[OrganisationErrorReason.SLUG_UNAVAILABLE]) {
          setUnavailableSlug(value.slug);
        } else {
          setFailed(true);
        }
      }
    },
  });

  const submitting = createOrganisation.isPending;
  return (
    <Page
      title={t`New organisation`}
      breadcrumbs={[
        { label: t`Organisations`, href: "/admin/organisations" },
        { label: t`New organisation` },
      ]}
      section="installation"
    >
      <form
        className="flex max-w-[480px] flex-col gap-8 pt-2.5"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void form.handleSubmit();
        }}
      >
        {failed ? <Alert>{t`Something went wrong. Try again.`}</Alert> : null}
        <div className="flex flex-col gap-4">
          <form.Field
            name="name"
            validators={{
              onChange: ({ value, fieldApi }) =>
                invalidFields(
                  value,
                  fieldApi.form.getFieldValue("slug"),
                  fieldApi.form.getFieldValue("email"),
                ).has("name")
                  ? t`Enter a name of up to 100 characters.`
                  : undefined,
            }}
          >
            {(field) => (
              <TextField
                label={t`Name`}
                value={field.state.value}
                onChange={(value) => {
                  field.handleChange(value);
                  if (!slugEdited) form.setFieldValue("slug", suggestSlug(value));
                }}
                onBlur={field.handleBlur}
                error={field.state.meta.errors[0]}
                isDisabled={submitting}
              />
            )}
          </form.Field>
          <form.Field
            name="slug"
            validators={{
              onChange: ({ value, fieldApi }) =>
                invalidFields(
                  fieldApi.form.getFieldValue("name"),
                  value,
                  fieldApi.form.getFieldValue("email"),
                ).has("slug")
                  ? t`Use 3 to 63 lowercase letters, digits, and hyphens. Start and end with a letter or a digit.`
                  : undefined,
            }}
          >
            {(field) => {
              const address = `${window.location.host}/${field.state.value}`;
              return (
                <TextField
                  label={t`Address`}
                  value={field.state.value}
                  onChange={(value) => {
                    setSlugEdited(true);
                    field.handleChange(value);
                  }}
                  onBlur={field.handleBlur}
                  hint={
                    <>
                      <span className="block break-all">{address}</span>
                      <span className="mt-1 block font-sans text-meta-regular">{t`You cannot change the address later.`}</span>
                    </>
                  }
                  error={
                    unavailableSlug === field.state.value
                      ? t`This address is not available.`
                      : field.state.meta.errors[0]
                  }
                  isDisabled={submitting}
                />
              );
            }}
          </form.Field>
        </div>
        <section className="flex flex-col gap-4">
          <div className="flex flex-col gap-1">
            <h2 className="text-heading-h3 text-text-primary">{t`First administrator`}</h2>
            <p className="text-body-regular text-text-secondary">
              {t`Runs the organisation and invites everyone else. You cannot open it yourself.`}
            </p>
          </div>
          <form.Field
            name="email"
            validators={{
              onChange: ({ value, fieldApi }) =>
                invalidFields(
                  fieldApi.form.getFieldValue("name"),
                  fieldApi.form.getFieldValue("slug"),
                  value,
                ).has("administrator_email")
                  ? t`Enter a valid e-mail address.`
                  : undefined,
            }}
          >
            {(field) => (
              <TextField
                label={t`E-mail address`}
                type="email"
                autoComplete="off"
                value={field.state.value}
                onChange={field.handleChange}
                onBlur={field.handleBlur}
                error={field.state.meta.errors[0]}
                isDisabled={submitting}
              />
            )}
          </form.Field>
        </section>
        <div className="flex gap-3">
          <Button type="submit" isDisabled={submitting}>
            {t`Create organisation`}
          </Button>
          <Link variant="plain" href="/admin/organisations">{t`Cancel`}</Link>
        </div>
      </form>
    </Page>
  );
}
