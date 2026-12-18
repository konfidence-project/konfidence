import { useLingui } from "@lingui/react/macro";
import { encode } from "uqr";

// The browser draws the code itself, so the key reaches no other host (web spec §9c, D-687).
export function QrCode(props: { value: string }) {
  const { t } = useLingui();
  const { data, size } = encode(props.value, { ecc: "M", border: 2 });
  let path = "";
  data.forEach((row, y) =>
    row.forEach((dark, x) => {
      if (dark) path += `M${x} ${y}h1v1h-1z`;
    }),
  );
  return (
    <svg
      role="img"
      aria-label={t`QR code for your authenticator app`}
      viewBox={`0 0 ${size} ${size}`}
      shapeRendering="crispEdges"
      className="size-48 max-w-full rounded-md bg-white"
    >
      <path d={path} fill="black" />
    </svg>
  );
}
