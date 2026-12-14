import { fetchJSON } from "./utils";

export type ActivityAction =
  | "browse"
  | "download"
  | "upload"
  | "edit"
  | "delete"
  | "move"
  | "search"
  | "share"
  | "";

export interface ActivityRecord {
  userID: number;
  username: string;
  ip: string;
  action: ActivityAction;
  path: string;
  lastSeen: number;
  active: number;
  received: number;
  sent: number;
}

export async function list() {
  return fetchJSON<ActivityRecord[]>(`/api/activity`, {});
}
