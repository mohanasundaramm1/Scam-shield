"use client";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { ChevronRight, ClockIcon, ShieldIcon } from "@/components/icons";
import { Shell } from "@/components/shell";
import { useCountdown } from "@/components/status-card";
import { Chip, ScreenNote } from "@/components/ui";
import { api, unwrap } from "@/lib/api";
import { OPEN_STATUSES, sortQueue, STATUS_TEXT, type CaseSummary } from "@/lib/cases";

const URG = { security: "bad", money: "warn", normal: "idle" } as const;

function Sla({ due }: { due: string }) {
  const left = useCountdown(due);
  const late = new Date(due).getTime() < Date.now();
  return <Chip kind={late ? "bad" : "info"}><ClockIcon size={12} />{late ? "Overdue" : left}</Chip>;
}

const Stat = ({ label, value, kind }: { label: string; value: number; kind?: "bad" | "warn" }) => (
  <div className="card px-5 py-4">
    <p className="eyebrow">{label}</p>
    <p className={`mono mt-1 text-3xl font-semibold ${kind === "bad" && value > 0 ? "text-bad" : kind === "warn" && value > 0 ? "text-warn" : ""}`}>{value}</p>
  </div>
);

export default function Fraud() {
  const [show, setShow] = useState<"open" | "all">("open");
  const q = useQuery({
    queryKey: ["cases"],
    queryFn: async () => unwrap(await api.GET("/v1/staff/cases", { params: { query: {} } })).cases,
    refetchInterval: 3000,
  });
  const all = q.data ?? [];
  const open = all.filter((c) => OPEN_STATUSES.has(c.status));
  const rows = sortQueue(all.filter((c) => show === "all" || OPEN_STATUSES.has(c.status)));
  return (
    <Shell role="fraud_officer">
      <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-3xl font-semibold tracking-tight">Fraud queue</h1>
          <p className="mt-1 text-muted">Sends that Scam Shield held for a person. Security cases first, then the oldest.</p>
        </div>
        <span className="mono flex items-center gap-2 rounded-full border border-line px-3 py-1.5 text-xs text-muted"><span aria-hidden className="pulse-dot h-2 w-2 rounded-full bg-good" />Live · refreshes every 3 s</span>
      </div>
      <div className="mb-5 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat label="Needs action" value={open.length} />
        <Stat label="Security urgency" value={open.filter((c) => c.urgency === "security").length} kind="bad" />
        <Stat label="Waiting 2nd approver" value={all.filter((c) => c.status === "awaiting_second_approval").length} kind="warn" />
        <Stat label="Released today" value={all.filter((c) => c.status === "released").length} />
      </div>
      <ScreenNote what="Every send that needs a person." look="Security cases first, then the oldest. The timer is the lab SLA." next="Open a case to log a call back, then approve or reject." />
      <section className="card">
        <div className="flex items-center justify-between border-b border-line px-5 py-3">
          <div className="flex gap-2" role="group" aria-label="Filter">
            {(["open", "all"] as const).map((v) => (
              <button key={v} aria-pressed={show === v} onClick={() => setShow(v)} className={`rounded-full px-4 py-1.5 text-sm font-medium ${show === v ? "bg-accent text-white" : "text-muted hover:text-ink"}`}>{v === "open" ? "Needs action" : "All cases"}</button>
            ))}
          </div>
          <span className="text-sm text-muted">{rows.length} {rows.length === 1 ? "case" : "cases"}</span>
        </div>
        {q.isError && <p role="alert" className="p-5 text-bad">Could not load the queue.</p>}
        {rows.length === 0 && !q.isLoading && (
          <div className="grid place-items-center gap-2 px-5 py-14 text-center"><ShieldIcon size={32} className="text-muted" /><p className="font-medium">No cases</p><p className="text-sm text-muted">When Scam Shield holds a send for review it shows up here.</p></div>
        )}
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead><tr className="eyebrow">{["Urgency", "SLA", "Customer", "Amount", "Top reason", "Opened", "Status", ""].map((h, i) => <th key={i} className="px-5 py-3 font-medium">{h}</th>)}</tr></thead>
            <tbody>
              {rows.map((c: CaseSummary) => (
                <tr key={c.case_id} className="border-t border-line hover:bg-surface-2">
                  <td className="px-5 py-3.5"><Link className="capitalize" href={`/fraud/${c.case_id}`}><Chip kind={URG[c.urgency]}>{c.urgency}</Chip></Link></td>
                  <td className="px-5">{OPEN_STATUSES.has(c.status) ? <Sla due={c.sla_due_at} /> : <span className="text-muted">—</span>}</td>
                  <td className="px-5 font-medium">{c.customer}</td>
                  <td className="mono px-5">{c.asset} ${c.amount_usd}</td>
                  <td className="px-5 text-muted">{c.top_reason?.replaceAll("_", " ") ?? "—"}</td>
                  <td className="whitespace-nowrap px-5 text-muted">{new Date(c.opened_at).toLocaleString()}</td>
                  <td className="px-5"><Chip kind={c.status === "released" ? "good" : OPEN_STATUSES.has(c.status) ? "warn" : "idle"}>{STATUS_TEXT[c.status]}</Chip></td>
                  <td className="px-5 text-right text-muted"><ChevronRight size={16} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </Shell>
  );
}
