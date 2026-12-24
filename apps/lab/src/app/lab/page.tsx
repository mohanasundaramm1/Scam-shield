"use client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { Shell } from "@/components/shell";
import { Button, Card, ScreenNote, Status } from "@/components/ui";
import { api, idempotencyKey, unwrap } from "@/lib/api";
import { useStream } from "@/lib/hooks";
import { killSwitchOn, metrics, sendsSeen, type LabEvent } from "@/lib/lab";

const MAX_EVENTS = 500;

function Inspector({ sendId, onLabel }: { sendId: string; onLabel: (id: string, l: "genuine" | "scam") => void }) {
  const q = useQuery({ queryKey: ["inspect", sendId], queryFn: async () => unwrap(await api.GET("/v1/lab/sends/{send_id}/inspect", { params: { path: { send_id: sendId } } })), refetchInterval: 3000 });
  const label = useMutation({
    mutationFn: async (l: "genuine" | "scam") => { unwrap(await api.POST("/v1/lab/sends/{send_id}/label", { params: { path: { send_id: sendId } }, body: { label: l } })); return l; },
    onSuccess: (l) => onLabel(sendId, l),
  });
  const d = q.data;
  if (q.isError) return <p role="alert" className="text-bad">Could not load {sendId}.</p>;
  if (!d) return <p className="text-muted">Loading…</p>;
  return (
    <div className="grid gap-4 text-sm">
      <p><span className="font-medium">{d.send.amount} {d.send.asset}</span> → {d.send.destination_display} · state <span className="font-mono">{d.send.state}</span> · evidence revision {d.evidence_revision}</p>
      <div><p className="font-medium">Score by factor</p>
        <ul>{d.factors.map((f) => <li key={f.code} className="flex justify-between"><span className="font-mono">{f.code}</span><span>+{f.points}</span></li>)}</ul></div>
      <p>Address screening: <span className="font-medium">{d.kyt_result?.risk ?? "unknown"}</span>{d.kyt_result?.categories?.length ? ` (${d.kyt_result.categories.join(", ")})` : ""}</p>
      <div><p className="font-medium">Tool calls</p>
        {d.tool_calls.length === 0 ? <p className="text-muted">None yet.</p> : (
          <table className="w-full text-left"><thead className="text-muted"><tr><th>Tool</th><th>Status</th><th>ms</th><th>At</th></tr></thead>
            <tbody>{d.tool_calls.map((c, i) => <tr key={i} className="border-t border-line"><td className="font-mono">{c.tool}</td><td>{c.status}</td><td>{c.latency_ms}</td><td>{new Date(c.at).toLocaleTimeString()}</td></tr>)}</tbody></table>)}</div>
      <p>Model route <span className="font-mono">{d.model_route}</span> · tokens in {d.tokens_in} / out {d.tokens_out} · cost ${d.cost_usd}</p>
      <div className="flex flex-wrap items-center gap-2">
        <span>Mark this send as:</span>
        <Button variant="ghost" onClick={() => label.mutate("genuine")} disabled={label.isPending}>Genuine</Button>
        <Button variant="ghost" onClick={() => label.mutate("scam")} disabled={label.isPending}>Scam</Button>
        {label.isSuccess && <span role="status" className="text-good">Saved: {label.data}</span>}
      </div>
    </div>
  );
}

export default function Lab() {
  const qc = useQueryClient();
  const [events, setEvents] = useState<LabEvent[]>([]);
  const [picked, setPicked] = useState<string | null>(null);
  const [labels, setLabels] = useState<Record<string, "genuine" | "scam">>({});
  useStream("/v1/lab/events", { platform: (d) => setEvents((old) => (old.some((e) => e.seq === (d as LabEvent).seq) ? old : [...old, d as LabEvent].slice(-MAX_EVENTS))) });
  const m = metrics(events);
  const paused = killSwitchOn(events);
  const sends = sendsSeen(events);
  const falseHolds = Object.entries(labels).filter(([id, l]) => l === "genuine" && events.some((e) => e.send_id === id && e.type === "transfers.send_state.v1" && e.data.to === "held_for_check")).length;
  const sw = useMutation({ mutationFn: async (p: boolean) => unwrap(await api.PUT("/v1/lab/killswitch", { body: { scope: "scam_shield", paused: p } })) });
  const reset = useMutation({
    mutationFn: async () => unwrap(await api.POST("/v1/lab/reset")),
    onSuccess: () => { setEvents([]); setPicked(null); setLabels({}); qc.clear(); },
  });
  return (
    <Shell role="lab_admin">
      <div className="flex items-center justify-between gap-3">
        <h1 className="text-3xl font-semibold">Lab panel</h1>
        <nav aria-label="Lab" className="flex gap-4 text-sm"><Link className="text-accent underline" href="/lab/rules">Rules</Link><Link className="text-accent underline" href="/lab/scenarios">Scenarios</Link></nav>
      </div>
      <ScreenNote what="Everything underneath the customer screens." look="The live feed, one send's score and tool calls, and the counters." next="Edit rules, or reset the world when a test is done." />
      <div className="grid gap-5 lg:grid-cols-2">
        <Card>
          <h2 className="mb-2 text-lg font-semibold">Controls</h2>
          <p className="mb-3 text-sm">Model mode: <span className="font-mono">mock</span> (scripted stand-in)</p>
          <div className="flex flex-wrap items-center gap-3">
            <Status kind={paused ? "bad" : "good"}>Scam shield agent: {paused ? "paused (kill switch on)" : "running"}</Status>
            <Button variant={paused ? "primary" : "danger"} disabled={sw.isPending} onClick={() => sw.mutate(!paused)}>{paused ? "Resume agent" : "Pause agent"}</Button>
            <Button variant="ghost" disabled={reset.isPending} onClick={() => { if (window.confirm("Reset the lab? All sends, cases and rule changes are cleared.")) reset.mutate(); }}>Reset lab</Button>
          </div>
          {(sw.isError || reset.isError) && <p role="alert" className="mt-2 text-bad">That did not work.</p>}
          <p className="mt-3 text-xs text-muted">Pausing sends new checks to the fallback form. Pause-all for one persona is not built yet.</p>
        </Card>
        <Card>
          <h2 className="mb-2 text-lg font-semibold">Metrics (since the feed was opened)</h2>
          <dl className="grid grid-cols-2 gap-2 text-sm sm:grid-cols-3">
            {([["Holds", m.holds], ["Cancellations", m.cancellations], ["Handoffs", m.handoffs], ["Released by rules", m.releasedByRules], ["Fallbacks", m.fallbacks], ["False holds*", falseHolds]] as const).map(([k, v]) => (
              <div key={k} className="rounded-xl bg-surface-2 p-3"><dt className="text-muted">{k}</dt><dd className="text-2xl font-semibold">{v}</dd></div>
            ))}
          </dl>
          <p className="mt-2 text-xs text-muted">*Held sends you marked "Genuine" in this session.</p>
        </Card>
        <Card>
          <h2 className="mb-2 text-lg font-semibold">Event stream</h2>
          <ol aria-live="off" className="max-h-96 overflow-y-auto font-mono text-xs">
            {events.length === 0 && <li className="text-muted">Waiting for events…</li>}
            {[...events].reverse().map((e) => (
              <li key={e.seq} className="border-t border-line py-1">
                <span className="text-muted">#{e.seq}</span> {e.type}{e.send_id && <> · <button className="text-accent underline" onClick={() => setPicked(e.send_id)}>{e.send_id}</button></>}
                <span className="text-muted"> {JSON.stringify(e.data)}</span>
              </li>
            ))}
          </ol>
        </Card>
        <Card>
          <h2 className="mb-2 text-lg font-semibold">Run inspector</h2>
          <label className="mb-3 grid gap-1 text-sm">Send
            <select className="min-h-11 rounded-xl border border-line bg-bg px-3" value={picked ?? ""} onChange={(e) => setPicked(e.target.value || null)}>
              <option value="">Pick a send…</option>{sends.map((s) => <option key={s}>{s}</option>)}
            </select>
          </label>
          {picked ? <Inspector sendId={picked} onLabel={(id, l) => setLabels((x) => ({ ...x, [id]: l }))} /> : <p className="text-muted">Pick a send, or click one in the stream.</p>}
        </Card>
      </div>
    </Shell>
  );
}
