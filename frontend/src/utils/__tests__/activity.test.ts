import { describe, expect, it } from "vitest";
import { withSpeeds } from "@/utils/activity";

const record = {
  userID: 1,
  username: "alice",
  ip: "203.0.113.5",
  action: "download" as const,
  path: "/a",
  lastSeen: 0,
  active: 1,
  received: 0,
  sent: 1000,
};

describe("withSpeeds", () => {
  it("shows no speed on the first poll", () => {
    expect(withSpeeds([record], [], 5)[0].downSpeed).toBe(0);
  });

  it("divides the difference by the elapsed time", () => {
    const first = withSpeeds([record], [], 0);
    const next = withSpeeds([{ ...record, sent: 6000 }], first, 5);
    expect(next[0].downSpeed).toBe(1000);
  });

  it("never reports a negative speed after a row is recreated", () => {
    const first = withSpeeds([record], [], 0);
    expect(withSpeeds([{ ...record, sent: 10 }], first, 5)[0].downSpeed).toBe(
      0
    );
  });
});
