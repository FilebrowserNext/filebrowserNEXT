import { fetchJSON } from "./utils";

export interface Favorite {
  path: string;
  isDir: boolean;
}

export async function list() {
  return fetchJSON<Favorite[]>(`/api/favorites`, {});
}

export async function set(path: string, favorite: boolean) {
  return fetchJSON<Favorite[]>(`/api/favorites`, {
    method: favorite ? "POST" : "DELETE",
    body: JSON.stringify({ path }),
  });
}
