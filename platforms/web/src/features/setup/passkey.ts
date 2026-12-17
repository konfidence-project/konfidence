export class PasskeyError extends Error {}

export function passkeysSupported(): boolean {
  return (
    typeof PublicKeyCredential !== "undefined" &&
    typeof PublicKeyCredential.parseCreationOptionsFromJSON === "function" &&
    typeof navigator.credentials?.create === "function"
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
