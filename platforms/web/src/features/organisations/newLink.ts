// A new invite link lives here between the form or the list and the page of the organisation.
// The router state is not an option: a browser keeps it across a reload, and the link must not
// survive one (web spec §9, D-657).
export type NewLink = { slug: string; url: string; email: string; expires: Date };

let pending: NewLink | undefined;

export function setNewLink(link: NewLink): void {
  pending = link;
}

// takeNewLink hands the link out once. A link for another organisation stays where it is.
export function takeNewLink(slug: string): NewLink | undefined {
  if (pending?.slug !== slug) return undefined;
  const link = pending;
  pending = undefined;
  return link;
}
