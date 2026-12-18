export class PasskeyError extends Error {}

// The page ended the request itself, through its AbortSignal. It is no failure and shows no error.
export class PasskeyAbortedError extends PasskeyError {}

// Passkey autofill on the e-mail field needs conditional mediation (web spec §7.1).
export async function conditionalPasskeysSupported(): Promise<boolean> {
  return (
    passkeysSupported() &&
    typeof PublicKeyCredential.isConditionalMediationAvailable === "function" &&
    (await PublicKeyCredential.isConditionalMediationAvailable())
  );
}

export function passkeysSupported(): boolean {
  return (
    typeof PublicKeyCredential !== "undefined" &&
    typeof PublicKeyCredential.parseCreationOptionsFromJSON === "function" &&
    typeof PublicKeyCredential.parseRequestOptionsFromJSON === "function" &&
    typeof navigator.credentials?.create === "function" &&
    typeof navigator.credentials?.get === "function"
  );
}

// creationOptionsJson is the publicKey member of PublicKeyCredentialCreationOptionsJSON.
// The result is RegistrationResponseJSON as a string.
export async function createPasskey(creationOptionsJson: string): Promise<string> {
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(
    JSON.parse(creationOptionsJson) as PublicKeyCredentialCreationOptionsJSON,
  );
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.create({ publicKey });
  } catch (err) {
    throw new PasskeyError("the passkey dialog ended without a credential", { cause: err });
  }
  if (!(credential && "toJSON" in credential)) {
    throw new PasskeyError("the browser returned no credential");
  }
  return JSON.stringify((credential as PublicKeyCredential).toJSON());
}

// requestOptionsJson is the publicKey member of PublicKeyCredentialRequestOptionsJSON.
// responseJson is AuthenticationResponseJSON, and credentialId is the raw ID the issuer needs.
// With conditional set, the request waits as autofill until the person picks a passkey or the
// signal ends it.
export async function getPasskey(
  requestOptionsJson: string,
  options: { conditional?: boolean; signal?: AbortSignal } = {},
): Promise<{ credentialId: Uint8Array; responseJson: string }> {
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(
    JSON.parse(requestOptionsJson) as PublicKeyCredentialRequestOptionsJSON,
  );
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.get({
      publicKey,
      ...(options.conditional ? { mediation: "conditional" as const } : {}),
      ...(options.signal ? { signal: options.signal } : {}),
    });
  } catch (err) {
    if (options.signal?.aborted) {
      throw new PasskeyAbortedError("the passkey request was ended", { cause: err });
    }
    throw new PasskeyError("the passkey dialog ended without a credential", { cause: err });
  }
  if (!(credential && "toJSON" in credential && "rawId" in credential)) {
    throw new PasskeyError("the browser returned no credential");
  }
  const found = credential as PublicKeyCredential;
  return {
    credentialId: new Uint8Array(found.rawId),
    responseJson: JSON.stringify(found.toJSON()),
  };
}
