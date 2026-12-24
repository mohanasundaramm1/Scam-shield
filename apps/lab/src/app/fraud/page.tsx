"use client";
import { Shell } from "@/components/shell";
import { t } from "@/lib/i18n";
export default function Fraud() {
  return <Shell role="fraud_officer"><h1 className="text-2xl font-semibold">Fraud queue</h1><p className="text-muted">{t("en", "comingFraud")}</p></Shell>;
}
