import { fetchJSON, fetchURL } from "./utils";

export type APIToken = {
  id: string;
  userId: number;
  name: string;
  prefix: string;
  scopes: string[];
  createdAt: string;
  expiresAt?: string;
  lastUsedAt?: string;
};

export type CreateAPITokenResponse = {
  token: string;
  apiToken: APIToken;
};

export function listTokens() {
  return fetchJSON<APIToken[]>("/api/tokens", {});
}

export async function createToken(
  name: string,
  scopes: string[],
  expiresInDays?: number
) {
  const res = await fetchURL("/api/tokens", {
    method: "POST",
    body: JSON.stringify({
      name,
      scopes,
      expiresInDays: expiresInDays || 0,
    }),
  });
  return res.json() as Promise<CreateAPITokenResponse>;
}

export function deleteToken(id: string) {
  return fetchURL(`/api/tokens/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}
