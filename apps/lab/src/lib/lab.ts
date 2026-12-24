// Pure helpers for the lab panel: they turn the event feed into numbers, and two texts into a line diff.

export type LabEvent = { seq: number; type: string; send_id: string; thread_id?: string; data: Record<string, unknown> };

export type Metrics = { holds: number; cancellations: number; handoffs: number; releasedByRules: number; fallbacks: number; blocked: number };

/** Counts from the feed. "Released by rules" is a send that reached `queued` by the rules' own decision, with no officer approval. */
export function metrics(events: LabEvent[]): Metrics {
  const m: Metrics = { holds: 0, cancellations: 0, handoffs: 0, releasedByRules: 0, fallbacks: 0, blocked: 0 };
  for (const e of events) {
    if (e.type === "agent.handoff.v1") m.handoffs++;
    if (e.type !== "transfers.send_state.v1") continue;
    const to = e.data.to, actor = e.data.actor;
    if (to === "held_for_check") m.holds++;
    else if (to === "cancelled") m.cancellations++;
    else if (to === "fallback_form") m.fallbacks++;
    else if (to === "blocked") m.blocked++;
    else if (to === "queued" && actor === "rules") m.releasedByRules++;
  }
  return m;
}

/** The kill switch as the server last announced it (the feed is the only place it is visible). */
export function killSwitchOn(events: LabEvent[]): boolean {
  for (let i = events.length - 1; i >= 0; i--) {
    const e = events[i]!;
    if (e.type === "killswitch.changed.v1" && e.data.scope === "scam_shield") return e.data.paused === true;
  }
  return false;
}

export function sendsSeen(events: LabEvent[]): string[] {
  return [...new Set(events.map((e) => e.send_id).filter(Boolean))].reverse();
}

export type DiffLine = { kind: "same" | "add" | "del"; text: string };

/** A line diff (longest common subsequence). Rule files are short, so the quadratic table is fine. */
export function diffLines(a: string, b: string): DiffLine[] {
  const x = a.split("\n"), y = b.split("\n");
  const t: number[][] = Array.from({ length: x.length + 1 }, () => new Array<number>(y.length + 1).fill(0));
  for (let i = x.length - 1; i >= 0; i--)
    for (let j = y.length - 1; j >= 0; j--) t[i]![j] = x[i] === y[j] ? t[i + 1]![j + 1]! + 1 : Math.max(t[i + 1]![j]!, t[i]![j + 1]!);
  const out: DiffLine[] = [];
  let i = 0, j = 0;
  while (i < x.length && j < y.length) {
    if (x[i] === y[j]) { out.push({ kind: "same", text: x[i]! }); i++; j++; }
    else if (t[i + 1]![j]! >= t[i]![j + 1]!) out.push({ kind: "del", text: x[i++]! });
    else out.push({ kind: "add", text: y[j++]! });
  }
  while (i < x.length) out.push({ kind: "del", text: x[i++]! });
  while (j < y.length) out.push({ kind: "add", text: y[j++]! });
  return out;
}
