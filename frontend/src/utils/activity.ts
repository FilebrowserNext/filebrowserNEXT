import type { ActivityRecord } from "@/api/activity";

export interface ActivityRow extends ActivityRecord {
  key: string;
  downSpeed: number;
  upSpeed: number;
}

// Speeds come from the difference between two polls. A counter that went back
// means the row expired and was recreated, so it starts again from zero.
export function withSpeeds(
  records: ActivityRecord[],
  previous: ActivityRow[],
  seconds: number
): ActivityRow[] {
  const before = new Map(previous.map((row) => [row.key, row]));
  const rate = (now: number, then: number | undefined) =>
    then === undefined || seconds <= 0 || now < then
      ? 0
      : (now - then) / seconds;

  return records.map((record) => {
    const key = `${record.userID}@${record.ip}`;
    const old = before.get(key);
    return {
      ...record,
      key,
      downSpeed: rate(record.sent, old?.sent),
      upSpeed: rate(record.received, old?.received),
    };
  });
}
