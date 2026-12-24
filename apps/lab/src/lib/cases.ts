import type { Schemas } from "./api";

export type CaseSummary = Schemas["CaseSummary"];
export type CaseDetail = Schemas["CaseDetail"];

/** Signals that make the release rules ask for a second call back. */
export const SEVERE = new Set(["remote_access", "told_what_to_say"]);

export const URGENCY_ORDER = { security: 0, money: 1, normal: 2 } as const;

/** Queue order from the spec: urgency first, then the oldest case. */
export function sortQueue<T extends Pick<CaseSummary, "urgency" | "opened_at">>(cases: T[]): T[] {
  return [...cases].sort((a, b) => URGENCY_ORDER[a.urgency] - URGENCY_ORDER[b.urgency] || a.opened_at.localeCompare(b.opened_at));
}

export const OPEN_STATUSES = new Set(["open", "awaiting_second_approval"]);

export const STATUS_TEXT: Record<CaseSummary["status"], string> = {
  open: "Open", awaiting_second_approval: "Waiting for a second approver", released: "Released", rejected: "Rejected",
  customer_cancelled: "Customer cancelled", blocked: "Blocked", hold_limit_cancelled: "Cancelled at the hold limit",
};

export const OUTCOMES = [
  ["genuine_confirmed", "Customer confirmed it is genuine"], ["scam_confirmed", "Customer confirmed it is a scam"],
  ["customer_unsure", "Customer is unsure"], ["no_answer", "No answer"], ["left_voicemail", "Left a voicemail"],
] as const;

export const ERROR_TEXT: Record<string, string> = {
  same_approver: "You already approved this case. A different officer must give the second approval.",
  callback_required: "A successful call back to the phone on file is needed first (two, for severe signals).",
  conflict: "The case changed. Reload and check the new evidence.",
  not_releasable: "This send can't be released right now.",
};
