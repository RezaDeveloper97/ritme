import { createTranslator } from "next-intl";
import { describe, expect, it } from "vitest";

import type { BbtCycle } from "@/entities/fertility";
import type { Reminder } from "@/entities/reminder";
import { formatNumber } from "@/shared/lib/date";

import {
  BBT_REMINDER_SOURCE,
  findBbtReminder,
  hasEnoughReadings,
  parseRange,
  todayReading,
  trimPlusDetail,
} from "./view";
import en from "../../../../messages/en/fertility.json";
import fa from "../../../../messages/fa/fertility.json";

const cycle: BbtCycle = {
  startDate: "2026-09-01",
  points: [
    { cycleDay: 2, date: "2026-09-02", value: 36.4 },
    { cycleDay: 5, date: "2026-09-05", value: 36.5 },
  ],
  coverline: null,
  fertileWindow: null,
  shiftDay: null,
  phase: null,
};

describe("fertility-bbt view model", () => {
  it("parses the range param", () => {
    expect(parseRange("3")).toBe(3);
    expect(parseRange("6")).toBe(6);
    expect(parseRange("2")).toBe(1);
    expect(parseRange(undefined)).toBe(1);
  });
  it("reads today only when the last point is today", () => {
    expect(todayReading(cycle, "2026-09-05")?.value).toBe(36.5);
    expect(todayReading(cycle, "2026-09-06")).toBeNull();
    expect(todayReading(undefined, "2026-09-05")).toBeNull();
  });
  it("needs 3 readings", () => {
    expect(hasEnoughReadings(cycle)).toBe(false);
  });
  const bbt: Reminder = {
    id: "1",
    type: "custom",
    title: "یادآوری دمای پایه",
    subtitle: null,
    notes: null,
    scheduledAt: null,
    recurrence: "daily",
    recurrenceTime: "07:00",
    startsOn: null,
    endsOn: null,
    isActive: true,
    source: BBT_REMINDER_SOURCE,
  };
  it("finds the reminder created in fa while the app is in en (stable key, not the title)", () => {
    expect(findBbtReminder([bbt], "BBT reminder")?.id).toBe("1");
    expect(findBbtReminder([{ ...bbt, title: "edited", recurrenceTime: "06:30" }], "BBT reminder")?.id).toBe("1");
    expect(findBbtReminder([{ ...bbt, isActive: false }], "BBT reminder")).toBeNull();
  });
  it("ignores the user's own reminder with the same title and time", () => {
    const own = { ...bbt, id: "2", source: null, title: "My 7am" };
    expect(findBbtReminder([own], "BBT reminder")).toBeNull();
    expect(findBbtReminder([own, bbt], "BBT reminder")?.id).toBe("1");
  });
  it("still finds a reminder created before the key existed by its current title", () => {
    const legacy = { ...bbt, source: null, title: "BBT" };
    expect(findBbtReminder([legacy], "BBT")?.id).toBe("1");
    expect(findBbtReminder([legacy], "Other")).toBeNull();
  });
});

describe("bbt.stats.gaps count", () => {
  // The count goes through formatNumber (Persian digits in fa) and must still
  // drive the English plural.
  const render = (locale: "fa" | "en", count: number) =>
    createTranslator({
      locale,
      // Only the fertility namespace is loaded; the cast satisfies the global type.
      messages: { fertility: locale === "fa" ? fa : en } as unknown as IntlMessages,
      namespace: "fertility",
    })(
      "bbt.stats.gaps",
      { count: formatNumber(count, locale) },
    );

  it("renders Persian digits in fa and keeps en plurals", () => {
    expect(render("fa", 3)).toBe("۳ روز جاافتاده");
    expect(render("en", 3)).toBe("3 days missed");
    expect(render("en", 1)).toBe("1 day missed");
  });
});

describe('trimPlusDetail', () => {
  const cycle = { startDate: null, points: [], coverline: 36.5, fertileWindow: null, shiftDay: 14, phase: null } as BbtCycle;
  it('drops coverline and shift for a locked user only', () => {
    expect(trimPlusDetail([cycle], true)[0]).toMatchObject({ coverline: null, shiftDay: null });
    expect(trimPlusDetail([cycle], false)[0]).toMatchObject({ coverline: 36.5, shiftDay: 14 });
  });
});
