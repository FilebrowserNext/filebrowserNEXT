import { theme as instanceDefault } from "./constants";

export type ThemeChoice = "system" | "light" | "dark";

const STORAGE_KEY = "theme-preference";
const DARK_QUERY = "(prefers-color-scheme: dark)";

// The default chosen by the administrator in the global settings. It applies to
// every browser that has not picked a theme of its own.
let instanceTheme: UserTheme = instanceDefault;

// Only used when the browser refuses to store the choice.
let sessionChoice: ThemeChoice | null = null;

function isChoice(value: string | null): value is ThemeChoice {
  return value === "system" || value === "light" || value === "dark";
}

export function setInstanceTheme(theme: UserTheme) {
  instanceTheme = theme;
  applyTheme();
}

// The choice of this browser, or else the one of the administrator. An empty
// administrator theme has always meant "follow the system".
export function getThemeChoice(): ThemeChoice {
  let stored: string | null = null;
  try {
    stored = localStorage.getItem(STORAGE_KEY);
  } catch (error) {
    // Storage can be blocked by the browser: the instance theme applies then.
    console.warn("Cannot read the theme preference", error);
  }
  if (isChoice(stored)) return stored;
  if (sessionChoice) return sessionChoice;
  return instanceTheme || "system";
}

export function setThemeChoice(choice: ThemeChoice) {
  try {
    localStorage.setItem(STORAGE_KEY, choice);
  } catch (error) {
    // The choice still applies until the page is closed.
    console.warn("Cannot save the theme preference", error);
    sessionChoice = choice;
  }
  applyTheme();
}

export function applyTheme() {
  const choice = getThemeChoice();
  const dark =
    choice === "system"
      ? window.matchMedia(DARK_QUERY).matches
      : choice === "dark";
  document.documentElement.className = dark ? "dark" : "light";
}

// Follows the system as it changes, for as long as the choice is "system".
export function initTheme() {
  applyTheme();
  window.matchMedia(DARK_QUERY).addEventListener("change", () => {
    if (getThemeChoice() === "system") applyTheme();
  });
}
