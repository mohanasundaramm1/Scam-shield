"use client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect, useState } from "react";
import { Shell } from "@/components/shell";
import { Button, Card, fieldClass, ScreenNote, Status } from "@/components/ui";
import { api, unwrap } from "@/lib/api";
import { diffLines } from "@/lib/lab";

export default function Rules() {
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["rule-sets"], queryFn: async () => unwrap(await api.GET("/v1/lab/rules")).rule_sets });
  const active = list.data?.find((r) => r.active);
  const [yaml, setYaml] = useState("");
  const [note, setNote] = useState("");
  const [reviewing, setReviewing] = useState(false);
  useEffect(() => { if (active && yaml === "") setYaml(active.yaml); }, [active, yaml]);
  const validate = useMutation({ mutationFn: async () => unwrap(await api.POST("/v1/lab/rules/validate", { body: { yaml } })) });
  const activate = useMutation({
    mutationFn: async () => unwrap(await api.POST("/v1/lab/rules", { body: { yaml, activation_note: note } })),
    onSuccess: (r) => { setReviewing(false); setNote(""); setYaml(r.yaml); validate.reset(); qc.invalidateQueries({ queryKey: ["rule-sets"] }); },
  });
  const diff = active ? diffLines(active.yaml, yaml) : [];
  const changed = diff.some((l) => l.kind !== "same");
  const valid = validate.data?.valid === true;
  return (
    <Shell role="lab_admin">
      <Link href="/lab" className="text-sm text-muted hover:text-ink">← Lab panel</Link>
      <h1 className="text-3xl font-semibold">Rules</h1>
      <ScreenNote what="The scoring rules that decide when a send is held." look="Validate shows how many golden test sends would change band." next="Activate needs a note and a higher version. Old sends keep the version they were scored with." />
      <div className="grid gap-5 lg:grid-cols-[1.4fr_1fr]">
        <Card>
          <label htmlFor="yaml" className="mb-1 block font-medium">Rule file (YAML){active ? ` — based on version ${active.version}` : ""}</label>
          <textarea id="yaml" className={`${fieldClass} h-96 font-mono text-sm`} spellCheck={false} value={yaml} onChange={(e) => { setYaml(e.target.value); setReviewing(false); validate.reset(); }} />
          <div className="mt-3 flex flex-wrap gap-3">
            <Button variant="ghost" disabled={!yaml || validate.isPending} onClick={() => validate.mutate()}>Validate</Button>
            <Button disabled={!valid || !changed} onClick={() => setReviewing(true)}>Review and activate</Button>
            {active && <Button variant="ghost" onClick={() => { setYaml(active.yaml); setReviewing(false); validate.reset(); }}>Discard changes</Button>}
          </div>
          {validate.data && (
            <div role="status" className="mt-3 text-sm">
              <Status kind={valid ? "good" : "bad"}>{valid ? "Valid" : "Not valid"}</Status>
              <ul className="list-disc pl-5 text-bad">{validate.data.errors?.map((e, i) => <li key={i}>{e}</li>)}</ul>
              {valid && <p className="mt-1">Golden vectors that change band: <span className="font-semibold">{validate.data.vector_band_changes}</span></p>}
            </div>
          )}
          {reviewing && (
            <div className="mt-4 rounded-xl border border-line p-3">
              <p className="mb-2 font-medium">Changes to be activated</p>
              <pre className="max-h-64 overflow-auto whitespace-pre-wrap text-xs">{diff.filter((l) => l.kind !== "same").map((l, i) => <div key={i} className={l.kind === "add" ? "text-good" : "text-bad"}>{l.kind === "add" ? "+ " : "- "}{l.text}</div>)}</pre>
              <label className="mt-3 grid gap-1 text-sm">Activation note (required)<input className={fieldClass} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} /></label>
              {activate.isError && <p role="alert" className="mt-2 text-bad">The server refused this rule set.</p>}
              <Button className="mt-3" disabled={!note.trim() || activate.isPending} onClick={() => activate.mutate()}>Activate</Button>
            </div>
          )}
        </Card>
        <Card>
          <h2 className="mb-2 text-lg font-semibold">History</h2>
          <ul className="grid gap-2 text-sm">
            {list.data?.map((r) => (
              <li key={r.version} className="rounded-xl border border-line p-3">
                <div className="flex justify-between"><span className="font-medium">Version {r.version}</span><Status kind={r.active ? "good" : "idle"}>{r.active ? "Active" : "Replaced"}</Status></div>
                <p className="font-mono text-xs text-muted">{r.sha256.slice(0, 16)}…</p>
                {r.activated_at && <p className="text-xs text-muted">{new Date(r.activated_at).toLocaleString()} · {r.activated_by}</p>}
                <button className="mt-1 text-accent underline" onClick={() => { setYaml(r.yaml); setReviewing(false); validate.reset(); }}>Load into editor</button>
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </Shell>
  );
}
