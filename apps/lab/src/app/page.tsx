"use client";
import Link from "next/link";
import { useEffect, useState } from "react";
import { Logo } from "@/components/logo";
import { Chains, Counter, Feed, Hygiene, InterceptPreview, Orchestrator, Sandbox, Simulator } from "@/components/landing/parts";

const DOCS = "https://github.com/mohanasundaramm1/Scam-shield/tree/main/docs/scam-shield";

/** The pill tells the truth: it asks the lab backend whether it is reachable. */
function useBackendUp() {
  const [up, setUp] = useState<boolean | null>(null);
  useEffect(() => {
    let live = true;
    const ping = () => fetch("/api/v1/lab/personas").then((r) => live && setUp(r.ok)).catch(() => live && setUp(false));
    ping();
    const id = setInterval(ping, 15000);
    return () => { live = false; clearInterval(id); };
  }, []);
  return up;
}

export default function Landing() {
  const up = useBackendUp();
  const [run, setRun] = useState(0);
  return (
    <div className="min-h-screen">
      <div role="note" className="border-b border-warn/25 bg-warn/10 px-4 py-1.5 text-center text-xs font-medium tracking-wide text-warn">Lab environment — no real money. Numbers marked “Sample” are illustrations.</div>
      <nav aria-label="Primary" className="sticky top-0 z-30 border-b border-line bg-bg/75 backdrop-blur-xl">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-4 px-4 py-3">
          <Link href="/" className="flex items-center gap-2 font-semibold"><Logo />Scam Shield</Link>
          <ul className="hidden items-center gap-6 text-sm text-muted md:flex">
            <li><a className="hover:text-ink" href="#radar">Live Threat Radar</a></li>
            <li><a className="hover:text-ink" href="#agents">AI Agents</a></li>
            <li><a className="hover:text-ink" href="#chains">Supported Chains</a></li>
            <li><a className="hover:text-ink" href={DOCS} target="_blank" rel="noreferrer">Docs</a></li>
          </ul>
          <div className="flex items-center gap-3">
            <span className="mono hidden items-center gap-2 rounded-full border border-line px-3 py-1 text-xs text-muted lg:inline-flex" role="status">
              <span aria-hidden className={`pulse-dot h-2 w-2 rounded-full ${up ? "bg-good" : up === false ? "bg-warn" : "bg-muted"}`} />
              {up ? "Lab agents online" : up === false ? "Lab backend offline" : "Checking lab…"}
            </span>
            <Link href="/start" className="rounded-xl bg-ink px-4 py-2 text-sm font-medium text-bg hover:bg-white">Launch Protection App</Link>
          </div>
        </div>
      </nav>

      <main className="mx-auto max-w-6xl px-4">
        <section className="grid items-center gap-10 py-16 lg:grid-cols-2 lg:py-24">
          <div>
            <p className="mono mb-4 inline-flex items-center gap-2 rounded-full border border-agent/30 bg-agent/10 px-3 py-1 text-xs text-agent"><span aria-hidden className="pulse-dot h-1.5 w-1.5 rounded-full bg-agent" />Autonomous pre-transaction defense</p>
            <h1 className="text-4xl font-semibold leading-[1.08] tracking-tight sm:text-5xl lg:text-6xl">Stop the scam <span className="text-agent">before</span> the signature.</h1>
            <p className="mt-5 max-w-xl text-lg text-muted">When a send looks like a scam, an AI agent pauses it and asks six plain questions, one at a time. It records your answers word for word and hands the case to a human fraud officer. Money only moves when two different people agree.</p>
            <div className="mt-8 flex flex-wrap gap-3">
              <a href="#sandbox" className="rounded-xl bg-agent px-5 py-3 font-medium text-accent-ink hover:brightness-110">Scan an address</a>
              <button onClick={() => { setRun((n) => n + 1); document.getElementById("hero-preview")?.scrollIntoView({ behavior: "smooth", block: "center" }); }} className="rounded-xl border border-line-strong px-5 py-3 font-medium hover:bg-white/5">Simulate threat</button>
            </div>
            <p className="mt-4 text-sm text-muted">No wallet connection needed. This lab runs on test networks with no real funds.</p>
          </div>
          <div id="hero-preview"><InterceptPreview runKey={run} /></div>
        </section>

        <section id="agents" aria-label="Agent showcase" className="scroll-mt-24">
          <div className="mb-5 flex items-end justify-between">
            <h2 className="text-2xl font-semibold tracking-tight">Agents that work together</h2>
            <span id="radar" className="scroll-mt-24 text-sm text-muted">Live Threat Radar (sample data)</span>
          </div>
          <div className="grid gap-5 lg:grid-cols-12">
            <Orchestrator />
            <Simulator />
            <Counter />
            <Hygiene />
            <Feed />
            <div id="chains" className="scroll-mt-24 lg:col-span-6 [&>section]:h-full"><Chains /></div>
          </div>
        </section>

        <div className="my-16"><Sandbox /></div>

        <section aria-label="Trust" className="grid gap-5 pb-16 md:grid-cols-3">
          {[
            ["No keys in the app", "The lab never asks for or stores a private key. Signing is a separate system."],
            ["Agents cannot move money", "The agent can only ask, record and hand off. Release needs two different fraud officers."],
            ["Rules you can read", "Every threshold and signal lives in plain YAML under version control, with a test for each."],
          ].map(([t, d]) => (
            <div key={t} className="rounded-[20px] border border-line bg-surface p-5"><p className="flex items-center gap-2 font-medium"><span aria-hidden className="text-good">✓</span>{t}</p><p className="mt-2 text-sm text-muted">{d}</p></div>
          ))}
        </section>
      </main>

      <footer className="border-t border-line">
        <div className="mx-auto grid max-w-6xl gap-8 px-4 py-10 text-sm sm:grid-cols-4">
          <div><p className="flex items-center gap-2 font-semibold"><Logo />Scam Shield</p><p className="mt-2 text-muted">A test bench for the crypto-send scam check. Not financial advice.</p></div>
          <div><p className="mb-2 font-medium">Product</p><ul className="grid gap-1 text-muted"><li><Link className="hover:text-ink" href="/start">Launch app</Link></li><li><a className="hover:text-ink" href="#sandbox">Scan sandbox</a></li><li><a className="hover:text-ink" href="#agents">Agents</a></li></ul></div>
          <div><p className="mb-2 font-medium">Roles</p><ul className="grid gap-1 text-muted"><li>Customer</li><li>Fraud officer</li><li>Lab admin</li></ul></div>
          <div><p className="mb-2 font-medium">Resources</p><ul className="grid gap-1 text-muted"><li><a className="hover:text-ink" href={DOCS} target="_blank" rel="noreferrer">Documentation</a></li><li>Rules (open YAML)</li></ul></div>
        </div>
      </footer>
    </div>
  );
}
