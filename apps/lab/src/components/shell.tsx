"use client";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { localeOf, useMe } from "@/lib/hooks";
import { t } from "@/lib/i18n";
import { ActivityIcon, BellIcon, HomeIcon, SearchIcon, SendIcon, UserIcon, WrenchIcon } from "./icons";
import { LabTools } from "./lab-tools";
import { Logo } from "./logo";
import { ThemeToggle } from "./theme-toggle";
import { Button } from "./ui";

const TABS = [
  { href: "/wallet", icon: HomeIcon, en: "Home", es: "Inicio" },
  { href: "/send", icon: SendIcon, en: "Send", es: "Enviar" },
  { href: "/activity", icon: ActivityIcon, en: "Activity", es: "Actividad" },
] as const;

/** Page frame. Customers get the exchange chrome (top bar on desktop, tab bar on phones). Staff get a plain bar. */
export function Shell({ children, role = "customer", wide = false }: { children: ReactNode; role?: "customer" | "fraud_officer" | "lab_admin"; wide?: boolean }) {
  const me = useMe();
  const router = useRouter();
  const path = usePathname();
  const loc = localeOf(me.data);
  const [menu, setMenu] = useState(false);
  const [lab, setLab] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const customer = role === "customer";
  useEffect(() => {
    if (me.isError || (me.data && me.data.role !== role)) router.replace("/");
  }, [me.isError, me.data, role, router]);
  useEffect(() => {
    const off = (e: MouseEvent) => { if (menuRef.current && !menuRef.current.contains(e.target as Node)) setMenu(false); };
    document.addEventListener("mousedown", off);
    return () => document.removeEventListener("mousedown", off);
  }, []);
  const active = (h: string) => path === h || (h === "/send" && path.startsWith("/send/"));
  const initial = me.data?.display_name.slice(0, 1) ?? "";
  return (
    <div className="pb-24 sm:pb-10">
      <div role="note" className="border-b border-warn/25 bg-warn/10 px-4 py-1 text-center text-xs font-medium text-warn">{t(loc, "labBanner")}</div>
      <header className="sticky top-0 z-30 border-b border-line bg-bg/85 backdrop-blur-xl">
        <div className="mx-auto flex h-16 max-w-6xl items-center gap-6 px-4">
          <Link href={customer ? "/wallet" : role === "fraud_officer" ? "/fraud" : "/lab"} className="flex items-center gap-2 text-lg font-semibold tracking-tight"><Logo />Marai X{!customer && <span className="text-sm font-normal text-muted">· {role === "fraud_officer" ? "Fraud console" : "Lab admin"}</span>}</Link>
          {customer && (
            <nav aria-label="Main" className="hidden items-center gap-1 text-sm sm:flex">
              {TABS.map((x) => (
                <Link key={x.href} href={x.href} aria-current={active(x.href) ? "page" : undefined} className={`rounded-full px-4 py-2 font-medium ${active(x.href) ? "bg-ink/8 text-ink" : "text-muted hover:text-ink"}`}>{x[loc]}</Link>
              ))}
              <span title="Not part of this test environment" className="cursor-not-allowed rounded-full px-4 py-2 text-muted/50">Markets</span>
              <span title="Not part of this test environment" className="cursor-not-allowed rounded-full px-4 py-2 text-muted/50">Earn</span>
            </nav>
          )}
          <div className="ml-auto flex items-center gap-1.5">
            {customer && <div className="mr-1 hidden w-56 items-center gap-2 rounded-full bg-surface-2 px-3 py-2 text-sm text-muted lg:flex"><SearchIcon size={16} />Search assets<kbd className="mono ml-auto text-[10px]">⌘K</kbd></div>}
            {customer && <button aria-label="Notifications (sample)" className="relative grid h-9 w-9 place-items-center rounded-full text-muted hover:bg-ink/5 hover:text-ink"><BellIcon /><span aria-hidden className="absolute right-2 top-2 h-2 w-2 rounded-full bg-accent" /></button>}
            <ThemeToggle />
            <div className="relative" ref={menuRef}>
              <button aria-label="Account menu" aria-expanded={menu} onClick={() => setMenu(!menu)} className="flex items-center gap-2 rounded-full py-1 pl-1 pr-2 hover:bg-ink/5">
                <span className="grid h-8 w-8 place-items-center rounded-full bg-accent text-sm font-semibold text-white">{initial}</span>
                <span className="hidden text-sm font-medium sm:block">{me.data?.display_name}</span>
              </button>
              {menu && (
                <div className="card absolute right-0 top-12 z-40 w-64 p-2 shadow-xl">
                  <div className="px-3 py-2"><p className="font-medium">{me.data?.display_name}</p><p className="text-xs text-muted">{customer ? (loc === "es" ? "Cuenta verificada" : "Verified account") : me.data?.role.replace("_", " ")}</p></div>
                  <Link href="/" onClick={() => setMenu(false)} className="block rounded-lg px-3 py-2 text-sm hover:bg-ink/5">{t(loc, "switchRole")}</Link>
                  <button onClick={() => { setMenu(false); setLab(true); }} className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-sm hover:bg-ink/5"><WrenchIcon size={16} />Lab tools</button>
                </div>
              )}
            </div>
          </div>
        </div>
      </header>
      <div className={`mx-auto px-4 pt-6 ${wide ? "max-w-6xl" : "max-w-6xl"}`}>
        {me.isLoading ? <p className="text-muted">{t(loc, "loading")}</p> : me.data?.role === role ? children : null}
      </div>
      {customer && me.data?.role === "customer" && (
        <nav aria-label="Main mobile" className="fixed inset-x-0 bottom-0 z-30 grid grid-cols-4 border-t border-line bg-bg/95 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl sm:hidden">
          {TABS.map((x) => (
            <Link key={x.href} href={x.href} aria-current={active(x.href) ? "page" : undefined} className={`flex flex-col items-center gap-0.5 py-2.5 text-[11px] ${active(x.href) ? "text-agent" : "text-muted"}`}><x.icon size={22} />{x[loc]}</Link>
          ))}
          <button onClick={() => setMenu(true)} className="flex flex-col items-center gap-0.5 py-2.5 text-[11px] text-muted"><UserIcon size={22} />{loc === "es" ? "Cuenta" : "Account"}</button>
        </nav>
      )}
      <LabTools open={lab} onClose={() => setLab(false)} customer={customer} />
    </div>
  );
}

export { Button };
