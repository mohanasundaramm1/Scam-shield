import raw from "./cases.generated.json";
import type { Message } from "./api";

export type LabCase = {
  id: string; category: string; persona_id: string; locale: string; known_gap: boolean; tags: string[];
  send: { asset: "BTC" | "ETH" | "USDC"; network: "bitcoin-testnet" | "ethereum-sepolia"; amount: string; destination_address: string; note?: string; lab_new_device?: boolean };
  turns: { after: string; text: string }[];
  expected: { route: string | null; band: string | null; final_state: string | null; agent_runs: boolean | null; agent_outcome: string | null; warning_required: boolean | null };
};

export const CASES = raw as unknown as LabCase[];
export const caseById = (id: string) => CASES.find((c) => c.id === id);

/** What the customer would type next. `waiting` while there is no open question; `no_script` when the case has no reply for it. */
export function nextTurn(messages: Message[], turns: LabCase["turns"]):
  | { kind: "type"; text: string; questionId: string; replyTo: string }
  | { kind: "waiting" }
  | { kind: "no_script"; label: string } {
  const last = messages[messages.length - 1];
  if (!last || last.role !== "agent" || !last.question_id) return { kind: "waiting" };
  const asked = messages.filter((m) => m.role === "agent" && m.question_id === last.question_id).length;
  const label = (asked > 1 ? "reask_" : "") + last.question_id;
  const turn = turns.find((t) => t.after === label);
  if (!turn) return { kind: "no_script", label };
  return { kind: "type", text: turn.text, questionId: last.question_id, replyTo: last.message_id };
}

export type Check = { name: string; expected: string; actual: string; ok: boolean };

/** Compare what the customer's own screens show with what the case expects. Score and signals need the admin inspector. */
export function compare(c: LabCase, actual: { route: string; band: string | null | undefined; state: string; warning: boolean }): Check[] {
  const rows: Check[] = [];
  const add = (name: string, expected: unknown, got: unknown) => {
    if (expected === null || expected === undefined) return;
    rows.push({ name, expected: String(expected), actual: String(got ?? "—"), ok: expected === got });
  };
  add("First state", c.expected.route, actual.route);
  add("Band", c.expected.band, actual.band);
  add("Final state", c.expected.final_state, actual.state);
  add("Warning shown", c.expected.warning_required, actual.warning);
  return rows;
}

/** The check is over when the send is no longer being checked or waiting for an answer. */
export const SETTLED = new Set(["awaiting_callback", "cooling_off", "queued", "signing", "submitted", "confirmed", "blocked", "cancelled", "failed"]);
