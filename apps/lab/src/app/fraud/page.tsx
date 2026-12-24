"use client";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { Shell } from "@/components/shell";
import { useCountdown } from "@/components/status-card";
import { Card, ScreenNote, Status } from "@/components/ui";
import { api, unwrap } from "@/lib/api";
import { OPEN_STATUSES, sortQueue, STATUS_TEXT, type CaseSummary } from "@/lib/cases";

function Sla({ due }: { due: string }) {
  const left = useCountdown(due);
  const late = new Date(due).getTime() < Date.now();
  return <Status kind={late ? "bad" : "warn"}>{late ? "Overdue" : left}</Status>;
}

export default function Fraud() {
  const [show, setShow] = useState<"open" | "all">("open");
  const q = useQuery({
    queryKey: ["cases"],
    queryFn: async () => unwrap(await api.GET("/v1/staff/cases", { params: { query: {} } })).cases,
    refetchInterval: 3000,
  });
  const rows = sortQueue((q.data ?? []).filter((c) => show === "all" || OPEN_STATUSES.has(c.status)));
  return (
    <Shell role="fraud_officer">
      <h1 className="text-3xl font-semibold">Fraud queue</h1>
      <ScreenNote what="Every send that needs a person." look="Security cases first, then the oldest. The timer is the lab SLA." next="Open a case to log a call back, then approve or reject." />
      <Card>
        <div className="mb-3 flex gap-2" role="group" aria-label="Filter">
          {(["open", "all"] as const).map((v) => (
            <button key={v} aria-pressed={show === v} onClick={() => setShow(v)} className={`min-h-11 rounded-xl border px-4 ${show === v ? "border-accent text-ink" : "border-line text-muted"}`}>{v === "open" ? "Needs action" : "All cases"}</button>
          ))}
        </div>
        {q.isError && <p role="alert" className="text-bad">Could not load the queue.</p>}
        {rows.length === 0 && !q.isLoading && <p className="text-muted">No cases.</p>}
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="text-muted"><tr>{["Urgency", "SLA", "Customer", "Amount", "Top reason", "Opened", "Status"].map((h) => <th key={h} className="py-2 pr-4 font-medium">{h}</th>)}</tr></thead>
            <tbody>
              {rows.map((c: CaseSummary) => (
                <tr key={c.case_id} className="border-t border-line">
                  <td className="py-3 pr-4"><Link className="font-medium text-accent underline" href={`/fraud/${c.case_id}`}>{c.urgency}</Link></td>
                  <td className="pr-4">{OPEN_STATUSES.has(c.status) ? <Sla due={c.sla_due_at} /> : "—"}</td>
                  <td className="pr-4">{c.customer}</td>
                  <td className="pr-4">{c.asset} ${c.amount_usd}</td>
                  <td className="pr-4">{c.top_reason ?? "—"}</td>
                  <td className="pr-4">{new Date(c.opened_at).toLocaleString()}</td>
                  <td><Status kind={c.status === "released" ? "good" : OPEN_STATUSES.has(c.status) ? "warn" : "idle"}>{STATUS_TEXT[c.status]}</Status></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </Shell>
  );
}
