"use client";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { AGENTS, CHAINS, FEED, simulateScan, type Verdict } from "./data";

export const Tile = ({ children, className = "", title, tag }: { children: ReactNode; className?: string; title: string; tag?: string }) => (
  <section className={`glow flex flex-col rounded-[20px] border border-line bg-surface p-5 ${className}`}>
    <header className="mb-4 flex items-center justify-between gap-2">
      <h3 className="text-sm font-medium text-muted">{title}</h3>
      {tag && <span className="mono rounded-full border border-line px-2 py-0.5 text-[10px] uppercase tracking-wider text-muted">{tag}</span>}
    </header>
    {children}
  </section>
);

const Dot = ({ c }: { c: string }) => <span aria-hidden className={`pulse-dot inline-block h-2 w-2 rounded-full ${c}`} />;

/** Hero card: a malicious approval arrives, the agents scan it, the shield blocks it. Loops. `runKey` restarts it. */
export function InterceptPreview({ runKey }: { runKey: number }) {
  const [step, setStep] = useState(0);
  useEffect(() => {
    setStep(0);
    const id = setInterval(() => setStep((s) => (s + 1) % 6), 1300);
    return () => clearInterval(id);
  }, [runKey]);
  const blocked = step >= 4;
  return (
    <div className="relative overflow-hidden rounded-[20px] border border-line-strong bg-surface p-5 shadow-[0_30px_80px_-30px_rgba(6,182,212,0.25)]" aria-label="Live agent defense preview (simulation)">
      <div className="mb-4 flex items-center justify-between">
        <span className="flex items-center gap-2 text-sm font-medium"><Dot c="bg-agent" />Live agent defense</span>
        <span className="mono rounded-full border border-line px-2 py-0.5 text-[10px] uppercase tracking-wider text-muted">Simulation</span>
      </div>
      <div className={`rounded-xl border p-4 transition-colors ${blocked ? "border-bad/40 bg-bad/[0.06]" : "border-warn/40 bg-warn/[0.06]"}`}>
        <p className="text-xs uppercase tracking-wider text-muted">Incoming request</p>
        <p className="mt-1 font-medium">Token approval · setApprovalForAll</p>
        <p className="mono mt-2 break-all text-xs text-muted">to 0x9c05b1…e7D2 · unverified contract · asks for unlimited USDC</p>
      </div>
      <ul className="mt-4 grid gap-2">
        {AGENTS.map((a, i) => {
          const done = step > i, active = step === i;
          const flagged = done && (a.id === "drain" || a.id === "audit");
          return (
            <li key={a.id} className="flex items-center justify-between gap-3 rounded-lg border border-line bg-bg px-3 py-2 text-sm">
              <span className="flex items-center gap-2">
                <span aria-hidden className={`h-2 w-2 rounded-full ${flagged ? "bg-bad" : done ? "bg-good" : active ? "pulse-dot bg-agent" : "bg-muted/40"}`} />
                {a.name}
              </span>
              <span className="mono text-xs text-muted">{done ? (flagged ? "flagged" : "clear") : active ? "scanning…" : "queued"}</span>
            </li>
          );
        })}
      </ul>
      <div aria-live="polite" className={`mt-4 flex items-center justify-between rounded-xl border px-4 py-3 transition-all ${blocked ? "rise border-bad/50 bg-bad/10 text-bad" : "border-line text-muted"}`}>
        <span className="font-semibold">{blocked ? "Blocked before signing" : "Waiting for verdict"}</span>
        <span className="mono text-xs">{blocked ? "no funds moved" : "pre-sign"}</span>
      </div>
    </div>
  );
}

export function Orchestrator() {
  return (
    <Tile title="Active multi-agent orchestrator" tag="Sample telemetry" className="lg:col-span-6 lg:row-span-2">
      <div className="grid flex-1 content-start gap-4">
        <div className="mx-auto flex items-center gap-2 rounded-full border border-agent/40 bg-agent/10 px-4 py-2 text-sm font-medium text-agent"><Dot c="bg-agent" />Orchestrator · routes every pending signature</div>
        <div aria-hidden className="mx-auto h-8 w-px bg-gradient-to-b from-agent/60 to-transparent" />
        <ul className="grid gap-3 sm:grid-cols-2">
          {AGENTS.map((a) => (
            <li key={a.id} className="rounded-xl border border-line bg-bg p-4">
              <div className="flex items-center justify-between"><span className="flex items-center gap-2 text-sm font-medium"><Dot c="bg-agent" />{a.name}</span><span className="mono text-xs text-good">{a.ms} ms</span></div>
              <p className="mt-1 text-sm text-muted">{a.what}</p>
              <div className="mt-3 h-1 overflow-hidden rounded bg-white/5"><div className="sweep h-full w-1/3 rounded bg-agent/70" style={{ animation: "sweep 2.4s linear infinite" }} /></div>
            </li>
          ))}
        </ul>
        <p className="mono text-xs text-muted">Agents run in parallel · target end-to-end &lt; 120 ms · the agents can add review, they can never release money.</p>
      </div>
    </Tile>
  );
}

export const Simulator = () => (
  <Tile title="Pre-sign transaction simulator" tag="Sample" className="lg:col-span-6">
    <div className="grid gap-2 text-sm">
      <div className="mono flex items-center justify-between rounded-lg border border-line bg-bg px-3 py-2"><span className="text-muted">You send</span><span className="text-ink">−1.5 ETH</span></div>
      <div className="mono flex items-center justify-between rounded-lg border border-bad/40 bg-bad/[0.07] px-3 py-2"><span className="text-bad">⚠ Unlimited USDC approval flagged</span><span className="text-bad">∞ USDC</span></div>
      <div className="mono flex items-center justify-between rounded-lg border border-line bg-bg px-3 py-2"><span className="text-muted">You receive</span><span className="text-muted">nothing</span></div>
    </div>
    <span className="mt-4 inline-flex w-fit items-center gap-2 rounded-full border border-bad/50 bg-bad/10 px-3 py-1 text-sm font-medium text-bad">Blocked by Sentinel Agent</span>
  </Tile>
);

export const Counter = () => (
  <Tile title="Live threat counter" tag="Sample" className="lg:col-span-3">
    <p className="mono text-3xl font-semibold tracking-tight">$142.8M<span className="text-agent">+</span></p>
    <p className="mt-1 text-sm text-muted">total value protected</p>
    <p className="mono mt-4 text-xl text-good">1,284</p>
    <p className="text-sm text-muted">malicious contracts neutralised, last 24 h</p>
  </Tile>
);

export function Hygiene() {
  const r = 46, c = 2 * Math.PI * r, score = 96;
  return (
    <Tile title="Wallet hygiene score" tag="Sample" className="lg:col-span-3">
      <div className="flex items-center gap-4">
        <svg width="112" height="112" viewBox="0 0 112 112" role="img" aria-label={`Hygiene score ${score} out of 100`}>
          <circle cx="56" cy="56" r={r} fill="none" stroke="rgba(255,255,255,0.08)" strokeWidth="9" />
          <circle cx="56" cy="56" r={r} fill="none" stroke="#10b981" strokeWidth="9" strokeLinecap="round" strokeDasharray={`${(c * score) / 100} ${c}`} transform="rotate(-90 56 56)" />
          <text x="56" y="54" textAnchor="middle" className="mono" fill="#f8fafc" fontSize="26" fontWeight="600">{score}</text>
          <text x="56" y="72" textAnchor="middle" fill="#94a3b8" fontSize="11">/ 100</text>
        </svg>
        <div className="text-sm"><p className="font-medium text-good">Protected</p><p className="mt-1 text-muted">0 stale approvals, 1 permission to review</p></div>
      </div>
    </Tile>
  );
}

export const Feed = () => (
  <Tile title="Real-time threat feed" tag="Sample" className="lg:col-span-6">
    <div className="relative h-44 overflow-hidden rounded-xl border border-line bg-bg" role="log" aria-label="Recent neutralised threats (sample)">
      <ul className="ticker mono text-xs" style={{ animation: "ticker 26s linear infinite" }}>
        {[...FEED, ...FEED].map((e, i) => (
          <li key={i} className="flex items-center justify-between gap-3 border-b border-line px-3 py-2.5">
            <span className="flex items-center gap-2"><span aria-hidden className="h-1.5 w-1.5 rounded-full bg-warn" /><span className="text-ink">{e.addr}</span></span>
            <span className="text-muted">{e.kind}</span>
            <span className="text-muted">{e.ago} ago</span>
          </li>
        ))}
      </ul>
      <div aria-hidden className="pointer-events-none absolute inset-x-0 top-0 h-8 bg-gradient-to-b from-bg to-transparent" />
      <div aria-hidden className="pointer-events-none absolute inset-x-0 bottom-0 h-8 bg-gradient-to-t from-bg to-transparent" />
    </div>
  </Tile>
);

export const Chains = () => (
  <Tile title="Multi-chain coverage" className="lg:col-span-6">
    <ul className="grid grid-cols-2 gap-2 sm:grid-cols-3">
      {CHAINS.map((c) => (
        <li key={c.name} className="group flex items-center gap-3 rounded-xl border border-line bg-bg px-3 py-2.5 transition hover:border-line-strong">
          <span aria-hidden className="mono grid h-8 w-8 place-items-center rounded-full bg-white/5 text-[10px] text-muted grayscale transition group-hover:grayscale-0" style={{ color: undefined }}>
            <span className="transition group-hover:[color:var(--c)]" style={{ ["--c" as string]: c.hue }}>{c.short}</span>
          </span>
          <span className="text-sm leading-tight">{c.name}<span className={`block text-xs ${c.live ? "text-good" : "text-muted"}`}>{c.live ? "Live in this lab" : "Roadmap"}</span></span>
        </li>
      ))}
    </ul>
  </Tile>
);

const LEVEL = {
  safe: { label: "Looks safe", cls: "border-good/40 bg-good/10 text-good" },
  caution: { label: "Check first", cls: "border-warn/40 bg-warn/10 text-warn" },
  danger: { label: "High risk", cls: "border-bad/40 bg-bad/10 text-bad" },
} as const;
const SAMPLES = ["0x0000000000000000000000000000000000000dEaD", "https://uniswapp-claim.xyz/airdrop", "0x71C7656EC7ab88b098defB751B7401B5f6d8976F"];

export function Sandbox() {
  const [q, setQ] = useState("");
  const [res, setRes] = useState<{ v: Verdict; input: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  const run = (input: string) => {
    if (!input.trim()) return;
    setBusy(true); setRes(null);
    timer.current = setTimeout(() => { setRes({ v: simulateScan(input), input: input.trim() }); setBusy(false); }, 900);
  };
  return (
    <section id="sandbox" className="rounded-[20px] border border-line bg-surface p-6 sm:p-8">
      <h2 className="text-2xl font-semibold tracking-tight">Test a contract or URL</h2>
      <p className="mt-1 text-muted">Paste a wallet address, token contract or dApp link. The four agents give a breakdown. <span className="text-ink">Demo only: nothing leaves your browser and the verdict comes from simple patterns, not real threat data.</span></p>
      <form className="mt-5 flex flex-col gap-3 sm:flex-row" onSubmit={(e) => { e.preventDefault(); run(q); }}>
        <label htmlFor="scan-input" className="sr-only">Address, contract or URL to scan</label>
        <input id="scan-input" value={q} onChange={(e) => setQ(e.target.value)} placeholder="0x… or https://…" spellCheck={false} autoComplete="off"
          className="mono min-h-12 flex-1 rounded-xl border border-line-strong bg-bg px-4 py-2 text-sm text-ink placeholder:text-muted focus:border-agent" />
        <button type="submit" disabled={busy} className="min-h-12 rounded-xl bg-agent px-6 font-medium text-accent-ink transition hover:brightness-110 disabled:opacity-60">{busy ? "Agents scanning…" : "Run agent scan"}</button>
      </form>
      <div className="mt-3 flex flex-wrap gap-2 text-xs text-muted">Try:
        {SAMPLES.map((s) => <button key={s} type="button" onClick={() => { setQ(s); run(s); }} className="mono max-w-[220px] truncate rounded-full border border-line px-3 py-1 hover:border-agent/50 hover:text-ink">{s}</button>)}
      </div>
      <div aria-live="polite" className="mt-5">
        {busy && <p className="flex items-center gap-2 text-sm text-agent"><Dot c="bg-agent" />Orchestrator dispatched four agents…</p>}
        {res && (
          <div className="rise grid gap-4 lg:grid-cols-[220px_1fr]">
            <div className={`rounded-xl border p-4 ${LEVEL[res.v.level].cls}`}>
              <p className="text-xs uppercase tracking-wider opacity-80">Verdict</p>
              <p className="text-xl font-semibold">{LEVEL[res.v.level].label}</p>
              <p className="mono mt-1 text-sm">Safety score {res.v.score}/100</p>
            </div>
            <ul className="grid gap-2">
              {res.v.findings.map((f, i) => (
                <li key={i} className="flex items-start gap-3 rounded-lg border border-line bg-bg px-3 py-2 text-sm">
                  <span aria-hidden className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${f.ok ? "bg-good" : "bg-bad"}`} />
                  <span><span className="font-medium">{f.agent}</span> <span className="text-muted">— {f.text}</span></span>
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </section>
  );
}
