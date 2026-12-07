"use client";

import { PregnancyLogPage } from "./PregnancyLogPage";
import { PregnancySheetPage } from "./PregnancySheetPage";

const V1_TABS = ["symptoms", "weekly", "movement"];

/**
 * `/pregnancy/log` routing (B-N3-06):
 * - default (`[?date=]`) → the log sheet v2 on its pregnancy preset (`/logs/days`), what the pregnancy
 *   «+» and home tiles open;
 * - `?tab=symptoms` → «علائم روزانه»; `?tab=weekly|movement` → the weekly checkup and the kick log;
 * - `?tab=day` / `?focus=` (old links to the retired v2 day log, 2026-12-06: it repeated «علائم روزانه») →
 *   «علائم روزانه».
 */
export function PregnancyLogRoute({
  tab,
  date,
  focus,
}: {
  tab?: string;
  date?: string;
  focus?: string;
}) {
  if (tab && V1_TABS.includes(tab)) return <PregnancyLogPage initialTab={tab} />;
  if (tab === "day" || focus) return <PregnancyLogPage initialTab="symptoms" />;
  return <PregnancySheetPage date={date} />;
}
