import { describe, expect, it } from "vitest";

import { solarMonths, tehranDay } from "./signup-range";

describe("solarMonths", () => {
  // 2026-12-08 is 17 Azar 1405.
  const now = new Date("2026-12-08T09:00:00Z");

  it("starts with the current solar month as whole Gregorian days", () => {
    const [azar, aban, mehr] = solarMonths("fa", 12, now);
    expect(azar).toMatchObject({ key: "1405-09", from: "2026-11-22", to: "2026-12-21" });
    expect(aban).toMatchObject({ key: "1405-08", from: "2026-10-23", to: "2026-11-21" });
    expect(mehr).toMatchObject({ key: "1405-07", from: "2026-09-23", to: "2026-10-22" });
    expect(mehr?.label).toContain("مهر");
  });

  it("returns complete months only", () => {
    const months = solarMonths("en", 12, now);
    expect(months).toHaveLength(12);
    const oldest = months[11]!;
    expect(oldest.key).toBe("1404-10");
    expect(oldest.from).toBe("2025-12-22");
    expect(oldest.to).toBe("2026-01-20");
  });

  it("reads days in Tehran", () => {
    expect(tehranDay(new Date("2026-09-22T21:00:00Z"))).toBe("2026-09-23");
  });
});
