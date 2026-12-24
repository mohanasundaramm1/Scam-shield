"use client";
import { useState, type ReactNode } from "react";

export const Card = ({ children, className = "" }: { children: ReactNode; className?: string }) => (
  <section className={`card p-5 ${className}`}>{children}</section>
);

/** A short "what it is / what to look at / leads to" note per screen. Folded away by default so screens stay clean for a demo. */
export const ScreenNote = ({ what, look, next }: { what: string; look: string; next: string }) => {
  const [open, setOpen] = useState(false);
  return (
    <div className="mb-5 rounded-xl border border-line bg-surface/60 text-sm text-muted">
      <button type="button" aria-label="About this screen" aria-expanded={open} onClick={() => setOpen(!open)} className="flex w-full items-center gap-2 px-3 py-2 text-left hover:text-ink">
        <span aria-hidden className={`text-agent transition-transform ${open ? "rotate-90" : ""}`}>›</span>
        <span>About this screen</span>
        <span className="truncate text-xs opacity-70">{what}</span>
      </button>
      {open && (
        <dl className="grid gap-3 border-t border-line p-3 sm:grid-cols-3">
          <div><dt className="font-medium text-ink">What it is</dt><dd>{what}</dd></div>
          <div><dt className="font-medium text-ink">What to look at</dt><dd>{look}</dd></div>
          <div><dt className="font-medium text-ink">Leads to</dt><dd>{next}</dd></div>
        </dl>
      )}
    </div>
  );
};

const tone = { good: "bg-good", warn: "bg-warn", bad: "bg-bad", idle: "bg-muted", info: "bg-accent" } as const;

/** A status dot is never alone: it always carries its words. Live states (info, warn) pulse. */
export const Status = ({ kind, children }: { kind: keyof typeof tone; children: ReactNode }) => (
  <span className="inline-flex items-center gap-2 text-sm">
    <span aria-hidden className={`h-2.5 w-2.5 rounded-full ${tone[kind]} ${kind === "info" ? "pulse-dot" : ""}`} />
    {children}
  </span>
);

export const Button = ({ variant = "primary", className = "", ...p }: React.ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "ghost" | "danger" | "agent" }) => {
  const look = {
    primary: "bg-accent text-white hover:brightness-110",
    agent: "bg-accent text-white hover:brightness-110",
    ghost: "border border-line-strong text-ink hover:bg-ink/5",
    danger: "border border-bad/50 text-bad hover:bg-bad/10",
  }[variant];
  return <button {...p} className={`min-h-11 rounded-xl px-4 py-2 font-medium transition disabled:cursor-not-allowed disabled:opacity-50 ${look} ${className}`} />;
};

export const fieldClass = "w-full min-h-11 rounded-xl border border-line-strong bg-surface-2 px-3 py-2 text-ink placeholder:text-muted focus:border-accent";

/** Small pill. Colour is never the only signal: pass words. */
export const Chip = ({ kind = "idle", children }: { kind?: "good" | "warn" | "bad" | "idle" | "info"; children: ReactNode }) => {
  const c = { good: "text-good bg-good/10", warn: "text-warn bg-warn/10", bad: "text-bad bg-bad/10", idle: "text-muted bg-ink/5", info: "text-agent bg-accent/10" }[kind];
  return <span className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium ${c}`}>{children}</span>;
};
