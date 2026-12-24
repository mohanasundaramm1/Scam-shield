import type { ReactNode } from "react";

export const Card = ({ children, className = "" }: { children: ReactNode; className?: string }) => (
  <section className={`rounded-2xl border border-line bg-surface p-5 ${className}`}>{children}</section>
);

/** A "what it is / what to look at / leads to" note, shown under each screen title (style from the wireframe sample). */
export const ScreenNote = ({ what, look, next }: { what: string; look: string; next: string }) => (
  <dl className="mb-5 grid gap-2 rounded-xl border border-line bg-surface-2 p-3 text-sm text-muted sm:grid-cols-3">
    <div><dt className="font-medium text-ink">What it is</dt><dd>{what}</dd></div>
    <div><dt className="font-medium text-ink">What to look at</dt><dd>{look}</dd></div>
    <div><dt className="font-medium text-ink">Leads to</dt><dd>{next}</dd></div>
  </dl>
);

const tone = { good: "bg-good", warn: "bg-warn", bad: "bg-bad", idle: "bg-muted", info: "bg-accent" } as const;

/** A status dot is never alone: it always carries its words. */
export const Status = ({ kind, children }: { kind: keyof typeof tone; children: ReactNode }) => (
  <span className="inline-flex items-center gap-2 text-sm">
    <span aria-hidden className={`h-2.5 w-2.5 rounded-full ${tone[kind]}`} />
    {children}
  </span>
);

export const Button = ({ variant = "primary", className = "", ...p }: React.ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "ghost" | "danger" }) => {
  const look = {
    primary: "bg-accent text-accent-ink hover:brightness-110",
    ghost: "border border-line text-ink hover:bg-surface-2",
    danger: "border border-bad text-bad hover:bg-surface-2",
  }[variant];
  return <button {...p} className={`min-h-11 rounded-xl px-4 py-2 font-medium disabled:cursor-not-allowed disabled:opacity-50 ${look} ${className}`} />;
};

export const fieldClass = "w-full min-h-11 rounded-xl border border-line bg-bg px-3 py-2 text-ink placeholder:text-muted";
