// The icons of the navigation, drawn on the grid of the other icons of the shell.
const paths = {
  organisations: "M7.5 3h5v4h-5zM2.5 13h5v4h-5zM12.5 13h5v4h-5zM10 7v3M5 13v-3h10v3",
  settings:
    "M8.6 2.5h2.8l.4 2 1.6.9 1.9-.7 1.4 2.5-1.5 1.3v1.9l1.5 1.3-1.4 2.5-1.9-.7-1.6.9-.4 2H8.6l-.4-2-1.6-.9-1.9.7-1.4-2.5 1.5-1.3V9.5l-1.5-1.3 1.4-2.5 1.9.7 1.6-.9zM12.5 10a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0z",
};

export function NavIcon(props: { name: keyof typeof paths }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 20 20"
      className="size-4 shrink-0 fill-none stroke-current stroke-[1.5]"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={paths[props.name]} />
    </svg>
  );
}
