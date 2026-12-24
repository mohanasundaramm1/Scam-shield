"use client";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { localeOf, useMe } from "@/lib/hooks";
import { t } from "@/lib/i18n";
import { Logo } from "./logo";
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
    <div className="pb-24">
      <div role="note" className="border-b border-warn/25 bg-warn/10 px-4 py-1.5 text-center text-xs font-medium tracking-wide text-warn">{t(loc, "labBanner")}</div>
      <header className="sticky top-0 z-20 mb-6 border-b border-line bg-bg/75 backdrop-blur-xl"><div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-4 py-3">
        <Link href={role === "customer" ? "/send" : "/"} className="flex items-center gap-2 text-base font-semibold"><Logo />Marai X</Link>
        {me.data?.role === "customer" && role === "customer" && (
          <nav aria-label="Main" className="hidden items-center gap-1 text-sm sm:flex">
            <Link className="rounded-lg px-3 py-1.5 text-muted hover:bg-white/5 hover:text-ink" href="/send">{t(loc, "send")}</Link>
            <Link className="rounded-lg px-3 py-1.5 text-muted hover:bg-white/5 hover:text-ink" href="/activity">{loc === "es" ? "Actividad" : "Activity"}</Link>
          </nav>
        )}
        <div className="flex items-center gap-3 text-sm text-muted">
          {me.data && <span className="hidden items-center gap-2 sm:inline-flex"><span aria-hidden className="grid h-7 w-7 place-items-center rounded-full bg-surface-2 text-xs text-ink">{me.data.display_name.slice(0, 1)}</span>{me.data.display_name}</span>}
          <Link href="/" className="rounded-xl border border-line-strong px-3 py-2 text-ink hover:bg-white/5">{t(loc, "switchRole")}</Link>
        </div>
      </div></header>
      <div className="mx-auto max-w-6xl px-4">
      {me.isLoading ? <p className="text-muted">{t(loc, "loading")}</p> : me.data?.role === role ? children : null}
      {me.data?.role === "customer" && role === "customer" && (
        <nav aria-label="Main mobile" className="fixed inset-x-0 bottom-0 z-20 flex justify-around border-t border-line bg-bg/90 py-2 backdrop-blur-xl sm:hidden">
          <Link className="px-4 py-2" href="/send">{t(loc, "send")}</Link>
          <Link className="px-4 py-2" href="/activity">{loc === "es" ? "Actividad" : "Activity"}</Link>
        </nav>
      )}
      </div>
    </div>
  );
}

export { Button };
