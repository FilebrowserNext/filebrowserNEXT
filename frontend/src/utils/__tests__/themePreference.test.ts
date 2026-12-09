import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/utils/constants", () => ({ theme: "" }));

describe("theme preference", () => {
  const storage = new Map<string, string>();
  const html = { className: "" };
  let systemDark = false;
  let onSystemChange: () => void = () => undefined;

  beforeEach(() => {
    vi.resetModules();
    storage.clear();
    html.className = "";
    systemDark = false;
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => storage.set(key, value),
    });
    vi.stubGlobal("document", { documentElement: html });
    vi.stubGlobal("window", {
      matchMedia: () => ({
        get matches() {
          return systemDark;
        },
        addEventListener: (_: string, listener: () => void) => {
          onSystemChange = listener;
        },
      }),
    });
  });

  it("follows the system when nothing is chosen", async () => {
    const { getThemeChoice, applyTheme } =
      await import("@/utils/themePreference");
    systemDark = true;
    applyTheme();

    expect(getThemeChoice()).toBe("system");
    expect(html.className).toBe("dark");
  });

  it("uses the theme of the administrator until the browser chooses", async () => {
    const m = await import("@/utils/themePreference");
    m.setInstanceTheme("dark");
    expect(m.getThemeChoice()).toBe("dark");
    expect(html.className).toBe("dark");

    m.setThemeChoice("light");
    m.setInstanceTheme("dark");
    expect(m.getThemeChoice()).toBe("light");
    expect(html.className).toBe("light");
  });

  it("lets a browser follow the system although the administrator forced a theme", async () => {
    const m = await import("@/utils/themePreference");
    m.setInstanceTheme("light");
    systemDark = true;
    m.setThemeChoice("system");

    expect(html.className).toBe("dark");
  });

  it("changes with the system only while following it", async () => {
    const m = await import("@/utils/themePreference");
    m.initTheme();
    systemDark = true;
    onSystemChange();
    expect(html.className).toBe("dark");

    m.setThemeChoice("light");
    systemDark = false;
    systemDark = true;
    onSystemChange();
    expect(html.className).toBe("light");
  });

  it("ignores a stored value that is not a theme", async () => {
    storage.set("theme-preference", "purple");
    const { getThemeChoice } = await import("@/utils/themePreference");

    expect(getThemeChoice()).toBe("system");
  });

  it("still works when the browser blocks its storage", async () => {
    const blocked = () => {
      throw new Error("SecurityError");
    };
    vi.stubGlobal("localStorage", { getItem: blocked, setItem: blocked });
    vi.spyOn(console, "warn").mockImplementation(() => undefined);
    const m = await import("@/utils/themePreference");

    m.initTheme();
    expect(html.className).toBe("light");

    m.setThemeChoice("dark");
    expect(html.className).toBe("dark");
  });
});
