import type { Client } from "@connectrpc/connect";
import type {
  Repository,
  RepositoryService,
} from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import type { DraftSource } from "./draftBody";
import { repositoryUrl } from "./rules";

// The stored form of a repository URL (repository spec §2), as far as the UI needs it to find a
// repository that the project knows. The core stays the judge of the form.
export function canonicalUrl(url: string): string {
  return repositoryUrl(url)
    .replace(/^git@github\.com:/i, "github.com/")
    .replace(/^https:\/\//i, "")
    .replace(/\/+$/, "")
    .replace(/\.git$/i, "")
    .toLowerCase();
}

// A login or token in front of the host never reaches the state or the draft (D-837). The form
// `git@github.com:` keeps its user, which names no secret.
export function stripUserinfo(url: string): string {
  return url
    .replace(/^([a-z][a-z0-9+.-]*:\/\/)[^/?#]*@/i, "$1")
    .replace(/^(?!git@)[^/@\s:]+(?::[^/@\s]*)?@/i, "");
}

// One repository has one credential. A change at one source goes to every source with the same
// canonical URL, and a source that gets a URL of another source takes its credential (D-938).
export function shareCredential(previous: DraftSource[], next: DraftSource[]): DraftSource[] {
  const result = [...next];
  next.forEach((source, index) => {
    const wanted = canonicalUrl(source.url);
    if (wanted === "") return;
    const before = previous[index];
    const others = result.flatMap((other, at) =>
      at !== index && canonicalUrl(other.url) === wanted ? [at] : [],
    );
    if (others.length === 0) return;
    if (before === undefined || canonicalUrl(before.url) !== wanted) {
      result[index] = { ...result[index]!, credentialId: result[others[0]!]!.credentialId };
    } else if (before.credentialId !== source.credentialId) {
      for (const at of others) result[at] = { ...result[at]!, credentialId: source.credentialId };
    }
  });
  return result;
}

// The repository of the project that a source names, by its ID or by its URL.
export function knownRepository(
  repositories: Repository[],
  source: Pick<DraftSource, "url" | "repositoryId">,
): Repository | undefined {
  if (source.repositoryId !== "") {
    const byId = repositories.find((repository) => repository.id === source.repositoryId);
    if (byId) return byId;
  }
  if (source.url.trim() === "") return undefined;
  const wanted = canonicalUrl(source.url);
  return repositories.find((repository) => canonicalUrl(repository.url) === wanted);
}

export type SavedRepositories = {
  // The sources with the ID of their repository.
  sources: DraftSource[];
  // The sources whose repository answered with another credential than the chosen one. Each
  // source of the list now holds the stored credential, and the step MUST stay open (web spec §9l.2).
  mismatched: number[];
};

// Creates the repository of each source that has none, and moves a known repository to the chosen
// credential (web spec §9l.2, D-938). A failure, such as `STALE_ETAG`, throws and leaves the
// repositories saved so far in place; the caller keeps the input.
export async function saveRepositories(args: {
  client: Client<typeof RepositoryService>;
  organisationId: string;
  projectId: string;
  // The read of the repositories of the project. Its etags are the ones of `UpdateRepository`.
  repositories: Repository[];
  sources: DraftSource[];
  // Called as soon as a source has its repository, so a later failure loses none of them.
  onSaved?: (index: number, source: DraftSource) => void;
}): Promise<SavedRepositories> {
  const { client, organisationId, projectId } = args;
  // Two sources may read one repository, so each call works on the newest row it knows.
  const known = new Map(args.repositories.map((repository) => [repository.id, repository]));
  const sources: DraftSource[] = [];
  const mismatched: number[] = [];
  // A repository that an earlier source already settled stays as it is, so two sources that read
  // it never undo each other.
  const settled = new Set<string>();

  for (const [index, source] of args.sources.entries()) {
    const existing = knownRepository([...known.values()], source);
    let repository = existing;
    if (existing === undefined) {
      const created = await client.createRepository({
        organisationId,
        projectId,
        repository: { url: repositoryUrl(source.url), credentialId: source.credentialId },
      });
      repository = created.repository;
      if (repository === undefined) throw new Error("the core created no repository");
      if (repository.credentialId !== source.credentialId) mismatched.push(index);
    } else if (!settled.has(existing.id) && existing.credentialId !== source.credentialId) {
      const updated = await client.updateRepository({
        organisationId,
        projectId,
        repository: { id: existing.id, credentialId: source.credentialId, etag: existing.etag },
        updateMask: { paths: ["credential_id"] },
      });
      repository = updated.repository;
      if (repository === undefined) throw new Error("the core updated no repository");
    }
    if (repository === undefined) throw new Error("no repository");
    known.set(repository.id, repository);
    settled.add(repository.id);
    const saved = { ...source, repositoryId: repository.id, credentialId: repository.credentialId };
    sources.push(saved);
    args.onSaved?.(index, saved);
  }
  return { sources, mismatched };
}
