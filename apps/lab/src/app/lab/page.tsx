"use client";
import { Shell } from "@/components/shell";
import { t } from "@/lib/i18n";
export default function Lab() {
  return <Shell role="lab_admin"><h1 className="text-2xl font-semibold">Lab panel</h1><p className="text-muted">{t("en", "comingLab")}</p></Shell>;
}
