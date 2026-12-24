"use client";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { SendIcon, ShieldIcon } from "@/components/icons";
import { Shell } from "@/components/shell";
import { Chip } from "@/components/ui";
import { api, unwrap } from "@/lib/api";
import { localeOf, useMe } from "@/lib/hooks";
import { shortAmount } from "@/lib/market";
import { plainState } from "@/lib/send-state";

export default function Activity() {
  const me = useMe();
  const loc = localeOf(me.data);
  const [tab, setTab] = useState<"all" | "paused">("all");
  const sends = useQuery({ queryKey: ["sends"], enabled: !!me.data, queryFn: async () => unwrap(await api.GET("/v1/sends")).sends, refetchInterval: 4000 });
  const feed = useQuery({ queryKey: ["activity"], enabled: !!me.data, queryFn: async () => unwrap(await api.GET("/v1/activity")).items });
  const rows = (sends.data ?? []).filter((s) => tab === "all" || ["held_for_check", "paused_scam_check", "fallback_form", "awaiting_callback", "cooling_off", "blocked"].includes(s.state));
  const T = loc === "es" ? { h: "Actividad", all: "Todo", paused: "Con revisión", none: "Nada por aquí todavía.", hist: "Historial de eventos" } : { h: "Activity", all: "All", paused: "Safety checked", none: "Nothing here yet.", hist: "Event history" };
  return (
    <Shell>
      <div className="mx-auto max-w-3xl">
        <h1 className="text-3xl font-semibold tracking-tight">{T.h}</h1>
        <div className="mt-4 inline-flex rounded-full bg-surface p-1 text-sm" role="tablist">
          {(["all", "paused"] as const).map((k) => <button key={k} role="tab" aria-selected={tab === k} onClick={() => setTab(k)} className={`rounded-full px-4 py-1.5 font-medium ${tab === k ? "bg-accent text-white" : "text-muted hover:text-ink"}`}>{T[k]}</button>)}
        </div>
        <section className="card mt-4 divide-y divide-line">
          {rows.length === 0 && <p className="p-6 text-sm text-muted">{T.none}</p>}
          {rows.map((s) => {
            const st = plainState(s.state, loc);
            return (
              <Link key={s.send_id} href={`/send/${s.send_id}`} className="flex items-center gap-3 px-5 py-4 hover:bg-surface-2">
                <span aria-hidden className="grid h-10 w-10 place-items-center rounded-full bg-surface-2 text-muted"><SendIcon size={18} /></span>
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{loc === "es" ? "Enviado a" : "Sent to"} <span className="mono text-sm">{s.destination_display}</span></p>
                  <p className="text-xs text-muted">{new Date(s.created_at).toLocaleString(loc)}{s.warning_required ? <span className="ml-2 inline-flex items-center gap-1 text-warn"><ShieldIcon size={12} />Scam Shield</span> : null}</p>
                </div>
                <div className="text-right"><p className="mono font-medium">−{shortAmount(s.amount)} {s.asset}</p><div className="mt-1"><Chip kind={st.kind}>{st.text}</Chip></div></div>
              </Link>
            );
          })}
        </section>
        <h2 className="eyebrow mb-2 mt-8">{T.hist}</h2>
        <section className="card divide-y divide-line">
          {feed.data?.map((i, n) => (
            <div key={n} className="flex flex-wrap items-baseline justify-between gap-2 px-5 py-3 text-sm">
              <span>{i.send_id ? <Link className="hover:text-agent" href={`/send/${i.send_id}`}>{i.text}</Link> : i.text}</span>
              <span className="text-xs text-muted">{i.actor} · {new Date(i.at).toLocaleString(loc)}</span>
            </div>
          ))}
        </section>
      </div>
    </Shell>
  );
}
