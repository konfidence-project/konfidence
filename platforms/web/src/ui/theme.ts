export type ThemeChoice = "system" | "light" | "dark";

const key = "konfidence.theme";

export function currentTheme(): ThemeChoice {
  const attr = document.documentElement.getAttribute("data-theme");
  return attr === "light" || attr === "dark" ? attr : "system";
}

export function chooseTheme(choice: ThemeChoice): void {
  const root = document.documentElement;
  if (choice === "system") {
    root.removeAttribute("data-theme");
  } else {
    root.setAttribute("data-theme", choice);
  }
  // The page changes even when the browser blocks the storage.
  try {
    if (choice === "system") {
      window.localStorage.removeItem(key);
    } else {
      window.localStorage.setItem(key, choice);
    }
  } catch {
    // Blocked storage counts as System on the next load.
  }
}
