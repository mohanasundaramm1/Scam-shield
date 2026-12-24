"use client";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { localeOf, useMe } from "@/lib/hooks";
import { t } from "@/lib/i18n";
import { Button } from "./ui";

/** Page frame: lab banner on every page, role switch, and a redirect to the picker when nobody is signed in. */
export function Shell({ children, role = "customer" }: { children: ReactNode; role?: "customer" | "fraud_officer" | "lab_admin" }) {
  const me = useMe();
  const router = useRouter();
  const loc = localeOf(me.data);
  useEffect(() => {
    if (me.isError || (me.data && me.data.role !== role)) router.replace("/");
  }, [me.isError, me.data, role, router]);
  return (
    <div className="mx-auto max-w-5xl px-4 pb-24">
      <div role="note" className="-mx-4 bg-warn px-4 py-1 text-center text-sm font-medium text-black">{t(loc, "labBanner")}</div>
      <header className="flex items-center justify-between gap-3 py-4">
        <div className="text-lg font-semibold">Scam Shield Lab</div>
        <div className="flex items-center gap-3 text-sm text-muted">
          {me.data && <span>{me.data.display_name}</span>}
          <Link href="/" className="rounded-xl border border-line px-3 py-2 text-ink hover:bg-surface-2">{t(loc, "switchRole")}</Link>
        </div>
      </header>
      {me.isLoading ? <p className="text-muted">{t(loc, "loading")}</p> : me.data?.role === role ? children : null}
      {me.data?.role === "customer" && role === "customer" && (
        <nav aria-label="Main" className="fixed inset-x-0 bottom-0 flex justify-around border-t border-line bg-surface py-2 sm:static sm:mt-8 sm:justify-start sm:gap-6 sm:border-0 sm:bg-transparent">
          <Link className="px-4 py-2" href="/send">{t(loc, "send")}</Link>
          <Link className="px-4 py-2" href="/activity">{loc === "es" ? "Actividad" : "Activity"}</Link>
        </nav>
      )}
    </div>
  );
}

export { Button };
