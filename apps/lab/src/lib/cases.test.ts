import { describe, expect, it } from "vitest";
import { sortQueue } from "./cases";

describe("queue order", () => {
  it("puts security before money before normal, then the oldest first", () => {
    const rows = [
      { id: "a", urgency: "normal", opened_at: "2026-11-27T10:00:00Z" },
      { id: "b", urgency: "security", opened_at: "2026-11-27T12:00:00Z" },
      { id: "c", urgency: "money", opened_at: "2026-11-27T09:00:00Z" },
      { id: "d", urgency: "security", opened_at: "2026-11-27T11:00:00Z" },
    ] as const;
    expect(sortQueue([...rows]).map((r) => r.id)).toEqual(["d", "b", "c", "a"]);
  });
});
