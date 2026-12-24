"use client";
import { useEffect, useState } from "react";
import type { Send } from "@/lib/api";
import { t, type Locale } from "@/lib/i18n";
import { CheckIcon, ClockIcon, PhoneIcon, ShieldIcon } from "./icons";
import { Button } from "./ui";

const PRE_SIGNING = new Set(["scoring", "held_for_check", "paused_scam_check", "fallback_form", "awaiting_callback", "cooling_off", "queued"]);
export const canCancel = (s: Send) => PRE_SIGNING.has(s.state);

export function useCountdown(until: string | null | undefined) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!until) return;
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [until]);
  if (!until) return null;
  const ms = Math.max(0, new Date(until).getTime() - now);
  const s = Math.floor(ms / 1000);
  return `${String(Math.floor(s / 3600)).padStart(2, "0")}:${String(Math.floor((s % 3600) / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`;
}

const TONE = {
  good: ["border-good/50 bg-surface", "text-good"], warn: ["border-warn/50 bg-surface", "text-warn"], bad: ["border-bad/50 bg-surface", "text-bad"],
  idle: ["border-line bg-surface", "text-muted"], info: ["border-accent/40 bg-surface", "text-agent"],
} as const;

export function StatusCard({ send, loc, phoneLast4, onCancel, cancelling }: { send: Send; loc: Locale; phoneLast4?: string; onCancel: () => void; cancelling: boolean }) {
  const left = useCountdown(send.state === "cooling_off" ? send.cooling_off_until : null);
  const st = send.state;
  let head: { kind: "good" | "warn" | "bad" | "idle" | "info"; title: string; sub?: string };
  switch (st) {
    case "scoring": head = { kind: "info", title: t(loc, "scoring"), sub: t(loc, "scoringSub") }; break;
    case "held_for_check": case "paused_scam_check": case "fallback_form": head = { kind: "warn", title: t(loc, "holdTitle"), sub: t(loc, "holdSub") }; break;
    case "awaiting_callback": head = { kind: "warn", title: t(loc, "callbackTitle"), sub: t(loc, "callbackSub", { last4: phoneLast4 ?? "••••" }) }; break;
    case "cooling_off": head = { kind: "warn", title: t(loc, "coolingTitle"), sub: t(loc, "coolingSub", { time: send.cooling_off_until ? new Date(send.cooling_off_until).toLocaleTimeString(loc) : "" }) }; break;
    case "blocked": head = { kind: "bad", title: t(loc, "blockedTitle"), sub: t(loc, "blockedSub") }; break;
    case "failed": head = { kind: "bad", title: t(loc, "failedTitle"), sub: send.reservation_status === "held" ? t(loc, "failedHeld") : t(loc, "failedReleased") }; break;
    case "cancelled": head = { kind: "idle", title: t(loc, "cancelledTitle"), sub: t(loc, "cancelledSub") }; break;
    default: head = { kind: st === "confirmed" ? "good" : "info", title: t(loc, `${st}Title` as "queuedTitle") };
  }
  const [box, ink] = TONE[head.kind];
  const Icon = st === "awaiting_callback" ? PhoneIcon : st === "confirmed" ? CheckIcon : st === "cooling_off" ? ClockIcon : ShieldIcon;
  return (
    <section className={`rounded-[20px] border p-5 sm:p-6 ${box}`}>
      <div className="flex items-start gap-4">
        <span aria-hidden className={`grid h-11 w-11 shrink-0 place-items-center rounded-full bg-surface-2 ${ink}`}><Icon size={22} /></span>
        <div aria-live="polite" className="min-w-0">
          <p className="text-xl font-semibold leading-snug">{head.title}</p>
          {head.sub && <p className="mt-1 text-muted">{head.sub}</p>}
        </div>
      </div>
      <p className="mono mt-4 rounded-xl bg-surface-2 px-3 py-2 text-sm text-muted">{send.amount} {send.asset} → {send.destination_display}</p>
      {left && <p className="mono mt-3 text-3xl font-semibold" aria-label={left}>{left}</p>}
      {send.processing_delayed && <p className="mt-2 text-sm text-warn">{t(loc, "delayed")}</p>}
      {send.warning_required && (send.explanations?.length ?? 0) > 0 && (
        <div role="note" className="mt-4 rounded-xl border border-warn/40 bg-warn/10 p-4">
          <p className="font-medium text-warn">{t(loc, "warning")}</p>
          <ul className="mt-1 list-disc pl-5 text-sm">{send.explanations?.map((e, i) => <li key={i}>{e}</li>)}</ul>
        </div>
      )}
      {canCancel(send) && <Button variant="danger" className="mt-4" disabled={cancelling} onClick={onCancel}>{cancelling ? t(loc, "cancelling") : t(loc, "cancel")}</Button>}
    </section>
  );
}

const TRACK = [
  { id: "created", en: "Send created", es: "Envío creado" },
  { id: "check", en: "Safety check", es: "Revisión de seguridad" },
  { id: "team", en: "Team review", es: "Revisión del equipo" },
  { id: "cool", en: "Cooling-off", es: "Periodo de espera" },
  { id: "sending", en: "Sending", es: "Enviando" },
  { id: "done", en: "Complete", es: "Completado" },
] as const;
const AT: Record<string, number> = { scoring: 0, held_for_check: 1, paused_scam_check: 1, fallback_form: 1, awaiting_callback: 2, cooling_off: 3, queued: 4, signing: 4, submitted: 4, confirmed: 5 };

/** Where the send is on its way. Steps the send never needed are not hidden: the list is the same for everyone. */
export function Timeline({ send, loc }: { send: Send; loc: Locale }) {
  const at = AT[send.state];
  const ended = at === undefined;
  return (
    <section className="card p-5">
      <h2 className="mb-4 font-semibold">{loc === "es" ? "Progreso" : "Progress"}</h2>
      <ol className="grid gap-0">
        {TRACK.map((s, i) => {
          const done = !ended && i < at!, now = !ended && i === at;
          return (
            <li key={s.id} aria-current={now ? "step" : undefined} className="relative flex gap-3 pb-4 last:pb-0">
              {i < TRACK.length - 1 && <span aria-hidden className={`absolute left-[11px] top-6 h-full w-px ${done ? "bg-accent" : "bg-line-strong"}`} />}
              <span aria-hidden className={`relative z-10 grid h-6 w-6 shrink-0 place-items-center rounded-full border text-[10px] ${done ? "border-accent bg-accent text-white" : now ? "border-accent bg-bg text-agent" : "border-line-strong bg-bg text-muted"}`}>
                {done ? <CheckIcon size={13} /> : now ? <span className="pulse-dot h-2 w-2 rounded-full bg-accent" /> : null}
              </span>
              <span className={`text-sm ${now ? "font-medium text-ink" : done ? "text-ink" : "text-muted"}`}>{s[loc]}{now && <span className="sr-only"> ({loc === "es" ? "ahora" : "now"})</span>}</span>
            </li>
          );
        })}
      </ol>
      {ended && <p className="mt-3 text-sm text-muted">{loc === "es" ? "Este envío terminó antes de completarse." : "This send ended before completing."}</p>}
    </section>
  );
}

export function Details({ send, loc }: { send: Send; loc: Locale }) {
  const rows: [string, string][] = [
    [loc === "es" ? "Importe" : "Amount", `${send.amount} ${send.asset}`], [loc === "es" ? "Valor aprox." : "Approx. value", `$${send.amount_usd}`],
    [t(loc, "to"), send.destination_display], [t(loc, "network"), send.network === "bitcoin-testnet" ? "Bitcoin testnet" : "Ethereum Sepolia"],
    [loc === "es" ? "Creado" : "Created", new Date(send.created_at).toLocaleString(loc)], [loc === "es" ? "Referencia" : "Reference", send.send_id],
  ];
  return (
    <section className="card p-5">
      <h2 className="mb-3 font-semibold">{loc === "es" ? "Detalles" : "Details"}</h2>
      <dl className="grid gap-2.5 text-sm">
        {rows.map(([k, v]) => <div key={k} className="flex items-start justify-between gap-4"><dt className="text-muted">{k}</dt><dd className="mono min-w-0 break-all text-right text-xs sm:text-sm">{v}</dd></div>)}
      </dl>
    </section>
  );
}
