// The token of an invite lives here while the person logs in to join (web spec §9c, D-677).
// The router state is not an option: a browser keeps it across a reload, and a reload during that
// login must lead to the invalid invite.
let pending: string | undefined;

export function setPendingInvite(token: string): void {
  pending = token;
}

// takePendingInvite hands the token out once.
export function takePendingInvite(): string {
  const token = pending ?? "";
  pending = undefined;
  return token;
}
