"use client";

import { useLocale, useTranslations } from "next-intl";
import { useMemo } from "react";

import { formatDate } from "@/shared/lib";
import { Button, Select, TextInput } from "@/shared/ui";

import { solarMonths } from "../model/signup-range";

export interface SignupRangeFilterProps {
  from: string;
  to: string;
  /** Legacy single-month filter (`YYYY-MM`) a saved segment may still carry. */
  cohort: string;
  onChange: (patch: { joined_from?: string; joined_to?: string; cohort?: string }) => void;
}

/**
 * Signup window of the directory: two days (Tehran, inclusive) plus a solar-month quick pick
 * («مهر ۱۴۰۵» fills 1–30 Mehr). Saved with the other filters, so a segment can be "signed up in Mehr".
 */
export function SignupRangeFilter({ from, to, cohort, onChange }: SignupRangeFilterProps) {
  const t = useTranslations("users");
  const locale = useLocale();
  const months = useMemo(() => solarMonths(locale), [locale]);
  const picked = months.find((m) => m.from === from && m.to === to)?.key ?? "";
  const custom = (from || to) && !picked;

  return (
    <fieldset className="m-0 flex min-w-0 flex-wrap items-end gap-2 border-0 p-0">
      <legend className="sr-only">{t("signupRange")}</legend>
      <Select
        label={t("signupRange")}
        className="w-40"
        value={custom ? "custom" : picked}
        onChange={(e) => {
          const m = months.find((x) => x.key === e.target.value);
          if (e.target.value === "") onChange({ joined_from: "", joined_to: "", cohort: "" });
          else if (m) onChange({ joined_from: m.from, joined_to: m.to, cohort: "" });
        }}
        options={[
          { value: "", label: t("statusAll") },
          ...(custom ? [{ value: "custom", label: t("signupCustom") }] : []),
          ...months.map((m) => ({ value: m.key, label: m.label })),
        ]}
      />
      <TextInput
        label={t("signupFrom")}
        type="date"
        dir="ltr"
        className="w-40"
        value={from}
        max={to || undefined}
        onChange={(e) => onChange({ joined_from: e.target.value, cohort: "" })}
      />
      <TextInput
        label={t("signupTo")}
        type="date"
        dir="ltr"
        className="w-40"
        value={to}
        min={from || undefined}
        onChange={(e) => onChange({ joined_to: e.target.value, cohort: "" })}
      />
      {cohort ? (
        <Button size="sm" variant="ghost" onClick={() => onChange({ cohort: "" })}>
          {t("cohort")}: <span dir="ltr">{cohort}</span> ✕
        </Button>
      ) : null}
      {from || to ? (
        <p className="m-0 basis-full text-[12px] text-ink-3">
          {t("signupSummary", {
            from: from ? formatDate(from, locale) : "…",
            to: to ? formatDate(to, locale) : "…",
          })}
        </p>
      ) : null}
    </fieldset>
  );
}
