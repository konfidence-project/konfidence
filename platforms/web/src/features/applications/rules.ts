import { t } from "@lingui/core/macro";
import { CreateApplicationRequestSchema } from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { CreateRepositoryRequestSchema } from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import {
  SourceKind,
  SourceRole,
} from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { violations } from "../../ui/apiError";
import type { DraftBody, DraftSource } from "./draftBody";
import { leftOver, type Target } from "./graph";

// One check per step. Each returns the text of each error by field, and an empty object when the
// input is fine. The rules come from the schema through `violations` (web spec §9l), so the UI and
// the core never disagree. The fields are `name`, `description`, `sources`, `sources.<i>.url`,
// `sources.<i>.ref`, `sources.<i>.paths`, `landscapes`, `graph`, `rings.<i>.name`, and `rings.<i>`.
export type Errors = Record<string, string>;

// The schema cannot know IDs that do not exist yet, so the checks use IDs of the right form.
const placeholder = (prefix: string) => `${prefix}_${"0".repeat(26)}`;

// The UI adds `https://` to the form without a scheme (web spec §9l.2).
export function repositoryUrl(url: string): string {
  const trimmed = url.trim();
  return /^[a-z][a-z0-9+.-]*:/i.test(trimmed) || trimmed.startsWith("git@")
    ? trimmed
    : `https://${trimmed}`;
}

function applicationInit(draft: DraftBody) {
  return {
    organisationId: placeholder("org"),
    projectId: placeholder("prj"),
    application: {
      name: draft.application.name,
      description: draft.application.description,
      sources: draft.sources.map((source) => ({
        role: source.role === "CHART" ? SourceRole.CHART : SourceRole.VALUES,
        kind: SourceKind.GIT,
        repositoryId: source.repositoryId === "" ? placeholder("rep") : source.repositoryId,
        ref:
          source.ref.kind === "BRANCH"
            ? { case: "branch" as const, value: source.ref.value }
            : { case: "tagPattern" as const, value: source.ref.value },
        paths: source.paths,
      })),
      graph: {
        rings: draft.graph.rings.map((ring) => ({
          name: ring.name,
          landscapeGroupIds: ring.groupIds,
          landscapeIds: ring.landscapeIds,
        })),
        edges: draft.graph.edges.map((edge) => ({ fromRing: edge.from, toRing: edge.to })),
      },
    },
  };
}

export function checkApplication(draft: DraftBody): Errors {
  const errors: Errors = {};
  for (const violation of violations(CreateApplicationRequestSchema, applicationInit(draft))) {
    if (violation.path === "application.name" || violation.ruleId === "application.name_required") {
      errors.name =
        draft.application.name === ""
          ? t`Enter a name.`
          : t`Use lowercase letters, digits, and hyphens, and start with a letter. At most 63 characters.`;
    } else if (violation.path === "application.description") {
      errors.description = t`Use at most 500 characters.`;
    }
  }
  return errors;
}

function pathsError(source: DraftSource, ruleId: string): string {
  if (source.role === "VALUES") {
    if (ruleId === "source.path_no_parent") return t`A file must not hold ..`;
    if (ruleId === "string.pattern") return t`Use a path relative to the repository root.`;
    return t`Enter files that end in .yaml or .yml.`;
  }
  if (ruleId === "source.path_no_parent") return t`The path must not hold ..`;
  if (ruleId === "string.pattern") return t`Use a path relative to the repository root.`;
  return t`Enter the chart path.`;
}

export function checkSources(draft: DraftBody): Errors {
  const errors: Errors = {};
  draft.sources.forEach((source, index) => {
    const url = source.url.trim();
    if (url === "") {
      errors[`sources.${index}.url`] = t`Enter a repository.`;
    } else {
      const bad = violations(CreateRepositoryRequestSchema, {
        organisationId: placeholder("org"),
        projectId: placeholder("prj"),
        repository: { url: repositoryUrl(url) },
      }).some(({ path }) => path.startsWith("repository"));
      if (bad) {
        errors[`sources.${index}.url`] =
          t`Enter a GitHub repository, such as github.com/<owner>/<name>.`;
      }
    }
  });
  for (const violation of violations(CreateApplicationRequestSchema, applicationInit(draft))) {
    const match = /^application\.sources(?:\[(\d+)\](?:\.([a-z_]+))?)?/.exec(violation.path);
    if (!match) continue;
    const index = match[1] === undefined ? undefined : Number(match[1]);
    const source = index === undefined ? undefined : draft.sources[index];
    if (index === undefined || !source) {
      errors.sources = t`Add one chart source.`;
      continue;
    }
    const field = match[2];
    if (field === "paths" || violation.ruleId.startsWith("source.")) {
      errors[`sources.${index}.paths`] = pathsError(source, violation.ruleId);
    } else if (field === "branch" || field === "tag_pattern" || field === undefined) {
      errors[`sources.${index}.ref`] =
        source.ref.kind === "BRANCH" ? t`Enter a branch.` : t`Enter a tag pattern.`;
    }
  }
  if (!draft.sources.some((source) => source.role === "CHART")) {
    errors.sources = t`Add one chart source.`;
  }
  return errors;
}

export function checkLandscapes(draft: DraftBody): Errors {
  const inRing = draft.graph.rings.some(
    (ring) => ring.groupIds.length + ring.landscapeIds.length > 0,
  );
  const picked = inRing || leftOver(draft).length > 0;
  return picked ? {} : { landscapes: t`Pick a landscape group or a landscape.` };
}

// `nameOf` gives the name of a target for the text of a target that is left over (Q-560).
export function checkGraph(draft: DraftBody, nameOf: (target: Target) => string): Errors {
  const errors: Errors = {};
  const left = leftOver(draft);
  if (left.length > 0) {
    const names = left.map(nameOf).join(", ");
    errors.graph = t`${names} sit in no ring.`;
  }
  // The schema judges the form of a ring name, so the UI and the core never disagree.
  const badNames = new Set<number>();
  for (const violation of violations(CreateApplicationRequestSchema, applicationInit(draft))) {
    const match = /^application\.graph\.rings\[(\d+)\]\.name$/.exec(violation.path);
    if (match) badNames.add(Number(match[1]));
  }
  const names = draft.graph.rings.map((ring) => ring.name);
  draft.graph.rings.forEach((ring, index) => {
    if (ring.groupIds.length + ring.landscapeIds.length === 0) {
      const label = ring.name || t`This ring`;
      errors[`rings.${index}`] = t`${label} holds nothing. Pick a target for it, or remove it.`;
    }
    if (names.indexOf(ring.name) !== index) {
      errors[`rings.${index}.name`] = t`Another ring has this name.`;
    } else if (badNames.has(index)) {
      errors[`rings.${index}.name`] =
        ring.name === ""
          ? t`Enter a name.`
          : t`Use lowercase letters, digits, and hyphens. At most 63 characters.`;
    }
  });
  if (draft.graph.rings.length === 0 && left.length === 0) {
    errors.graph = t`Add a ring.`;
  }
  return errors;
}

// The check of a step by its number, 1 to 4. The review has none of its own: it creates.
export function checkStep(
  step: number,
  draft: DraftBody,
  nameOf: (target: Target) => string,
): Errors {
  switch (step) {
    case 1:
      return checkApplication(draft);
    case 2:
      return checkSources(draft);
    case 3:
      return checkLandscapes(draft);
    case 4:
      return checkGraph(draft, nameOf);
    default:
      return {};
  }
}
