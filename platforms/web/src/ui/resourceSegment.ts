const idLength = 26;
const crockford = /^[0-9a-hjkmnp-tv-z]{26}$/;
const maxNameLength = 40;

// The ID without its type prefix, such as `01jfz…` of `prj_01jfz…`.
function bare(id: string): string {
  return id.slice(id.indexOf("_") + 1);
}

// `<name as slug>-<base32 ID>` (web spec §6). A name without a character of a-z0-9 leaves the ID alone.
export function formatResourceSegment(name: string, id: string): string {
  const slug = name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, maxNameLength)
    .replace(/^-+|-+$/g, "");
  return slug === "" ? bare(id) : `${slug}-${bare(id)}`;
}

// Returns the ID with its prefix, or undefined when the segment ends in no ID. The name part finds nothing.
export function parseResourceSegment(segment: string, prefix: string): string | undefined {
  let suffix: string;
  if (segment.length === idLength) {
    suffix = segment;
  } else if (segment.length > idLength + 1 && segment[segment.length - idLength - 1] === "-") {
    suffix = segment.slice(-idLength);
  } else {
    return undefined;
  }
  return crockford.test(suffix) ? `${prefix}_${suffix}` : undefined;
}
