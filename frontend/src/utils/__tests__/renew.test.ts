import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const store = {
  jwt: "",
  logoutTimer: null as number | null,
  setUser: vi.fn(),
  setLogoutTimer: vi.fn(),
  clearUser: vi.fn(),
};

vi.mock("@/stores/auth", () => ({ useAuthStore: () => store }));
vi.mock("@/router", () => ({ default: { push: vi.fn() } }));
vi.mock("@/stores/favorites", () => ({
  useFavoritesStore: () => ({ clear: vi.fn() }),
}));
vi.mock("@/utils/constants", () => ({
  authMethod: "json",
  baseURL: "",
  noAuth: false,
  logoutPage: "/login",
}));
vi.mock("@/utils/url", () => ({ encodePath: (p: string) => p }));

function token(id: string, userID = 1): string {
  const part = (value: object) =>
    Buffer.from(JSON.stringify(value)).toString("base64url");
  const exp = Math.floor(Date.now() / 1000) + 600;
  return `${part({ alg: "HS256" })}.${part({ jti: id, exp, user: { id: userID } })}.sig`;
}

// Mimics the server: a renewed token is revoked, and short-lived tokens always
// ask to be renewed.
function fakeServer(first: string) {
  const valid = new Set([first]);
  const calls: string[] = [];
  let issued = 0;

  const fetchMock = vi.fn(async (url: string, init: RequestInit) => {
    const sent = (init.headers as Record<string, string>)["X-Auth"];
    calls.push(url);
    await Promise.resolve();
    if (!valid.has(sent)) return new Response("401", { status: 401 });
    if (url === "/api/renew") {
      valid.delete(sent);
      const next = token(`renewed-${++issued}`);
      valid.add(next);
      return new Response(next, { headers: { "X-Renew-Token": "false" } });
    }
    return new Response("ok", { headers: { "X-Renew-Token": "true" } });
  });

  return { fetchMock, calls, valid };
}

describe("token renewal", () => {
  const storage = new Map<string, string>();

  beforeEach(() => {
    vi.resetModules();
    storage.clear();
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => storage.set(key, value),
    });
    vi.stubGlobal("document", { cookie: "" });
    vi.stubGlobal("window", { setTimeout: vi.fn(() => 1) });
    store.jwt = token("login");
    storage.set("jwt", store.jwt);
  });

  afterEach(() => vi.unstubAllGlobals());

  const renewCalls = (calls: string[]) =>
    calls.filter((url) => url === "/api/renew").length;

  it("sends a single renewal for concurrent requests", async () => {
    const server = fakeServer(store.jwt);
    vi.stubGlobal("fetch", server.fetchMock);
    const { fetchURL } = await import("@/api/utils");

    await Promise.all([fetchURL("/api/a", {}), fetchURL("/api/b", {})]);

    expect(renewCalls(server.calls)).toBe(1);
    expect(server.valid.has(store.jwt)).toBe(true);
  });

  it("replays a request sent with a token renewed elsewhere", async () => {
    const stale = store.jwt;
    const fresh = token("other-tab");
    const server = fakeServer(fresh);
    vi.stubGlobal("fetch", server.fetchMock);
    storage.set("jwt", fresh);
    const { fetchURL } = await import("@/api/utils");

    const res = await fetchURL("/api/a", {});

    expect(res.status).toBe(200);
    expect(server.calls).not.toContain("/api/logout");
    expect(store.jwt).not.toBe(stale);
  });

  it("still logs out when the current token is rejected", async () => {
    const server = fakeServer("something-else");
    vi.stubGlobal("fetch", server.fetchMock);
    const { fetchURL } = await import("@/api/utils");

    await expect(fetchURL("/api/a", {})).rejects.toMatchObject({
      status: 401,
    });
    expect(server.calls).toContain("/api/logout");
  });

  it("never switches to the token of another user", async () => {
    const own = store.jwt;
    const { sessionToken } = await import("@/utils/auth");

    storage.set("jwt", token("same-user"));
    expect(sessionToken(own)).toBe(storage.get("jwt"));
    storage.set("jwt", token("other-user", 2));
    expect(sessionToken(own)).toBe(own);
  });

  it("revokes the renewed token when logging out during a renewal", async () => {
    const server = fakeServer(store.jwt);
    vi.stubGlobal("fetch", server.fetchMock);
    const { renew, logout } = await import("@/utils/auth");

    await Promise.all([renew(store.jwt), logout()]);

    const sent = server.fetchMock.mock.calls.find(
      ([url]) => url === "/api/logout"
    )![1].headers as Record<string, string>;
    expect(server.valid.has(sent["X-Auth"])).toBe(true);
    expect(storage.get("jwt")).toBe("");
  });
});
