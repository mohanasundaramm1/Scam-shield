"use client";
import { useEffect, useState } from "react";
import type { Send } from "@/lib/api";
import { t, type Locale } from "@/lib/i18n";
import { Button, Card, Status } from "./ui";

const PRE_SIGNING = new Set(["scoring", "held_for_check", "paused_scam_check", "fallback_form", "awaiting_callback", "cooling_off", "queued"]);
export const canCancel = (s: Send) => PRE_SIGNING.has(s.state);
const STEPS = ["queued", "signing", "submitted", "confirmed"] as const;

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
  const stepIdx = STEPS.indexOf(st as (typeof STEPS)[number]);
  return (
    <Card>
      <div aria-live="polite">
        <Status kind={head.kind}><span className="text-lg font-semibold">{head.title}</span></Status>
        {head.sub && <p className="mt-1 text-muted">{head.sub}</p>}
      </div>
      <p className="mono mt-3 rounded-xl border border-line bg-bg px-3 py-2 text-sm text-muted">{send.amount} {send.asset} → {send.destination_display}</p>
      {left && <p className="mono mt-2 text-2xl" aria-label={left}>{left}</p>}
      {send.processing_delayed && <p className="mt-2 text-sm text-warn">{t(loc, "delayed")}</p>}
      {stepIdx >= 0 && (
        <ol aria-label={t(loc, "steps")} className="mt-4 flex flex-wrap gap-3 text-sm">
          {STEPS.map((x, i) => <li key={x} aria-current={i === stepIdx ? "step" : undefined} className={i <= stepIdx ? "text-ink" : "text-muted"}>{i <= stepIdx ? "● " : "○ "}{t(loc, `${x}Title` as "queuedTitle")}</li>)}
        </ol>
      )}
      {send.warning_required && (send.explanations?.length ?? 0) > 0 && (
        <div role="note" className="mt-4 rounded-xl border border-warn/40 bg-warn/[0.07] p-3">
          <p className="font-medium text-warn">{t(loc, "warning")}</p>
          <ul className="list-disc pl-5">{send.explanations?.map((e, i) => <li key={i}>{e}</li>)}</ul>
        </div>
      )}
      {canCancel(send) && <Button variant="danger" className="mt-4" disabled={cancelling} onClick={onCancel}>{cancelling ? t(loc, "cancelling") : t(loc, "cancel")}</Button>}
    </Card>
  );
}
