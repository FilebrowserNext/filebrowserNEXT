import { fetchJSON } from "./utils";

export interface Source {
  name: string;
  readOnly: boolean;
}

export async function list() {
  return fetchJSON<Source[]>(`/api/sources`, {});
}
