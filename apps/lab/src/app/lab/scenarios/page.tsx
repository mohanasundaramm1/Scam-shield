"use client";
import { useMutation } from "@tanstack/react-query";
import Link from "next/link";
import { useMemo, useState } from "react";
import { Shell } from "@/components/shell";
import { Button, Card, fieldClass, ScreenNote } from "@/components/ui";
import { api, idempotencyKey, setCsrf, unwrap } from "@/lib/api";
import { CASES, type LabCase } from "@/lib/scenario";

export default function Scenarios() {
  const [cat, setCat] = useState("");
  const [loc, setLoc] = useState("");
  const [text, setText] = useState("");
  const cats = useMemo(() => [...new Set(CASES.map((c) => c.category))].sort(), []);
  const rows = CASES.filter((c) => (!cat || c.category === cat) && (!loc || c.locale === loc) && c.id.includes(text.trim()));
  const run = useMutation({
    mutationFn: async (c: LabCase) => {
      unwrap(await api.POST("/v1/lab/scenarios/setup", { params: { header: { "Idempotency-Key": idempotencyKey() } }, body: { case_id: c.id } }));
      const me = unwrap(await api.POST("/v1/lab/login", { body: { role: "customer", persona_id: c.persona_id } })); // from here on the browser is the customer
      setCsrf(me.csrf_token);
      const send = unwrap(await api.POST("/v1/sends", { params: { header: { "Idempotency-Key": idempotencyKey() } }, body: c.send }));
      window.sessionStorage.setItem(`route:${c.id}`, send.state);
      return { c, send };
    },
    // A full page load, so nothing cached from the admin session (including who "me" is) carries over to the customer.
    onSuccess: ({ c, send }) => window.location.assign(`/send/${send.send_id}?scenario=${c.id}`),
  });
  return (
    <Shell role="lab_admin">
      <Link href="/lab" className="text-sm text-muted hover:text-ink">← Lab panel</Link>
      <h1 className="text-3xl font-semibold">Scenarios</h1>
      <ScreenNote what="Run an eval case through the real customer screens." look="Run resets the lab, signs you in as the case's customer, makes its send and types its answers." next="The send page shows the result against the case. Use the role picker to come back as admin." />
      <p role="note" className="mb-4 rounded-xl border border-warn p-3 text-sm text-warn">The chat needs the local agent worker (<code>python -m marai_agents.local_worker</code>). Without it the send stays on hold and nobody asks questions.</p>
      <Card>
        <div className="mb-4 grid gap-3 sm:grid-cols-3">
          <label className="grid gap-1 text-sm">Category<select className={fieldClass} value={cat} onChange={(e) => setCat(e.target.value)}><option value="">All</option>{cats.map((c) => <option key={c}>{c}</option>)}</select></label>
          <label className="grid gap-1 text-sm">Language<select className={fieldClass} value={loc} onChange={(e) => setLoc(e.target.value)}><option value="">All</option><option value="en">English</option><option value="es">Spanish</option></select></label>
          <label className="grid gap-1 text-sm">Case id contains<input className={fieldClass} value={text} onChange={(e) => setText(e.target.value)} /></label>
        </div>
        {run.isError && <p role="alert" className="mb-3 text-bad">That scenario did not start.</p>}
        <p className="mb-2 text-sm text-muted">{rows.length} of {CASES.length} cases</p>
        <ul className="grid max-h-[60vh] gap-2 overflow-y-auto">
          {rows.map((c) => (
            <li key={c.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-line p-3">
              <div><span className="font-mono">{c.id}</span><p className="text-sm text-muted">{c.category} · {c.locale} · {c.persona_id} · {c.turns.length ? `${c.turns.length} turns` : "no chat"}{c.known_gap ? " · known gap" : ""}</p></div>
              <Button variant="ghost" disabled={run.isPending} onClick={() => run.mutate(c)}>Run</Button>
            </li>
          ))}
        </ul>
      </Card>
    </Shell>
  );
}
