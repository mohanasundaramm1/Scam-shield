"use client";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { BuyIcon, ChevronRight, Coin, ReceiveIcon, SendIcon, ShieldIcon, SwapIcon } from "@/components/icons";
import { Shell } from "@/components/shell";
import { Chip } from "@/components/ui";
import { api, unwrap } from "@/lib/api";
import { localeOf, useMe } from "@/lib/hooks";
import { MARKET, shortAmount, sparkPath, usd } from "@/lib/market";
import { heldNow, NEEDS_YOU, plainState } from "@/lib/send-state";

const ACTIONS = [
  { label: "Send", icon: SendIcon, href: "/send" },
  { label: "Receive", icon: ReceiveIcon },
  { label: "Buy", icon: BuyIcon },
  { label: "Swap", icon: SwapIcon },
] as const;

export default function Wallet() {
  const me = useMe();
  const loc = localeOf(me.data);
  const sends = useQuery({ queryKey: ["sends"], enabled: !!me.data, queryFn: async () => unwrap(await api.GET("/v1/sends")).sends, refetchInterval: 4000 });
  const bal = me.data?.balances ?? [];
  const total = bal.reduce((s, b) => s + Number(b.usd), 0);
  const held = heldNow(sends.data);
  const needs = held.find((s) => NEEDS_YOU.has(s.state));
  return (
    <Shell>
      {me.data && (
        <div className="grid gap-5 lg:grid-cols-[1fr_380px]">
          <div className="grid content-start gap-5">
            <section className="card p-6">
              <p className="eyebrow">{loc === "es" ? "Saldo total" : "Total balance"}</p>
              <p className="mono mt-1 text-4xl font-semibold tracking-tight sm:text-5xl">{usd(total)}</p>
              <p className="mt-2 flex items-center gap-2 text-sm"><span className="text-good">▲ +1.42%</span><span className="text-muted">{loc === "es" ? "últimas 24 h" : "past 24 h"}</span></p>
              <div className="mt-6 grid grid-cols-4 gap-3 sm:max-w-md">
                {ACTIONS.map((a) => {
                  const inner = (<><span className={`grid h-12 w-12 place-items-center rounded-full ${"href" in a ? "bg-accent text-white" : "bg-surface-2 text-muted"}`}><a.icon /></span><span className="text-xs font-medium">{a.label}</span></>);
                  return "href" in a
                    ? <Link key={a.label} href={a.href} className="flex flex-col items-center gap-1.5">{inner}</Link>
                    : <button key={a.label} disabled title="Not part of this test environment" className="flex cursor-not-allowed flex-col items-center gap-1.5 opacity-60">{inner}</button>;
                })}
              </div>
            </section>

            <section className="card">
              <header className="flex items-center justify-between px-5 pt-5"><h2 className="text-lg font-semibold">{loc === "es" ? "Tus activos" : "Your assets"}</h2><span className="text-sm text-muted">{bal.length}</span></header>
              <ul className="mt-2 divide-y divide-line">
                {bal.map((b) => {
                  const m = MARKET[b.asset]!;
                  return (
                    <li key={b.asset} className="flex items-center gap-3 px-5 py-4">
                      <Coin asset={b.asset} size={40} />
                      <div className="min-w-0 flex-1"><p className="font-medium">{m.name}</p><p className="text-sm text-muted">{b.asset} · {usd(m.price)}</p></div>
                      <svg aria-hidden width="80" height="28" className="hidden sm:block"><path d={sparkPath(m.spark)} fill="none" stroke={m.change24h >= 0 ? "var(--good)" : "var(--bad)"} strokeWidth="1.8" /></svg>
                      <div className="w-36 whitespace-nowrap text-right"><p className="mono font-medium">{usd(Number(b.usd))}</p><p className="mono text-sm text-muted">{shortAmount(b.amount)} {b.asset}</p></div>
                      <span className={`mono hidden w-16 text-right text-sm sm:block ${m.change24h >= 0 ? "text-good" : "text-bad"}`}>{m.change24h >= 0 ? "+" : ""}{m.change24h.toFixed(2)}%</span>
                    </li>
                  );
                })}
              </ul>
            </section>

            <section className="card">
              <header className="flex items-center justify-between px-5 pt-5"><h2 className="text-lg font-semibold">{loc === "es" ? "Mercado" : "Market movers"}</h2><span className="text-xs text-muted">{loc === "es" ? "Datos de ejemplo" : "Sample data"}</span></header>
              <ul className="mt-2 grid divide-y divide-line sm:grid-cols-3 sm:divide-x sm:divide-y-0">
                {[["SOL", "Solana", 212.4, 4.8], ["ARB", "Arbitrum", 0.86, -2.1], ["MATIC", "Polygon", 0.41, 1.2]].map(([s, n, p, c]) => (
                  <li key={s as string} className="flex items-center justify-between px-5 py-3.5"><span><span className="block text-sm font-medium">{s}</span><span className="text-xs text-muted">{n}</span></span><span className="text-right"><span className="mono block text-sm">{usd(p as number)}</span><span className={`mono text-xs ${(c as number) >= 0 ? "text-good" : "text-bad"}`}>{(c as number) >= 0 ? "+" : ""}{c}%</span></span></li>
                ))}
              </ul>
            </section>
          </div>

          <div className="grid content-start gap-5">
            {needs ? (
              <section className="rounded-[20px] border border-warn/50 bg-surface p-5" aria-label="Scam Shield">
                <p className="eyebrow !text-warn">Scam Shield · needs you</p>
                <p className="mt-2 text-xl font-semibold">{loc === "es" ? "Un envío está en pausa" : "One send is paused"}</p>
                <p className="mt-1 text-sm text-muted">{loc === "es" ? "Responde unas preguntas rápidas para continuar." : "Answer a few quick questions so we can continue."}</p>
                <Link href={`/send/${needs.send_id}`} className="mt-4 inline-flex min-h-11 items-center gap-2 rounded-xl bg-accent px-4 font-medium text-white">{loc === "es" ? "Continuar revisión" : "Continue safety check"}<ChevronRight size={16} /></Link>
              </section>
            ) : (
              <section className="rounded-[20px] bg-accent p-5 text-white" aria-label="Scam Shield">
                <div className="flex items-center justify-between"><p className="text-[11px] font-medium uppercase tracking-widest text-white/80">Scam Shield · {loc === "es" ? "activo" : "on"}</p><ShieldIcon className="text-white/90" /></div>
                <p className="mt-3 text-2xl font-semibold leading-tight">{loc === "es" ? "Cada envío se revisa antes de firmar." : "Every send is checked before it is signed."}</p>
                <div className="mt-4 flex flex-wrap gap-2 text-xs"><span className="rounded-full bg-white/15 px-2.5 py-1">{sends.data?.length ?? 0} {loc === "es" ? "revisados" : "checked"}</span><span className="rounded-full bg-white/15 px-2.5 py-1">{held.length} {loc === "es" ? "en pausa" : "paused"}</span></div>
                <p className="mt-4 text-sm text-white/80">{loc === "es" ? "Si algo parece raro, pausamos el envío y te hacemos unas preguntas." : "If something looks unusual, we pause the send and ask a few quick questions."}</p>
              </section>
            )}
            <section className="card">
              <header className="flex items-center justify-between px-5 pt-5"><h2 className="text-lg font-semibold">{loc === "es" ? "Reciente" : "Recent"}</h2><Link href="/activity" className="text-sm text-agent">{loc === "es" ? "Ver todo" : "See all"}</Link></header>
              {sends.data?.length === 0 && <p className="px-5 py-6 text-sm text-muted">{loc === "es" ? "Aún no hay envíos." : "No sends yet. Your first send will show here."}</p>}
              <ul className="mt-2 divide-y divide-line">
                {sends.data?.slice(0, 5).map((s) => {
                  const st = plainState(s.state, loc);
                  return (
                    <li key={s.send_id}>
                      <Link href={`/send/${s.send_id}`} className="flex items-center gap-3 px-5 py-3.5 hover:bg-surface-2">
                        <span aria-hidden className="grid h-9 w-9 place-items-center rounded-full bg-surface-2 text-muted"><SendIcon size={16} /></span>
                        <div className="min-w-0 flex-1"><p className="truncate text-sm font-medium">{loc === "es" ? "Enviado a" : "Sent to"} {s.destination_display}</p><p className="mono text-xs text-muted">{shortAmount(s.amount)} {s.asset}</p></div>
                        <Chip kind={st.kind}>{st.text}</Chip>
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </section>
          </div>
        </div>
      )}
    </Shell>
  );
}
