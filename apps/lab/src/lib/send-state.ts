import type { Send } from "./api";

export const NEEDS_YOU = new Set(["held_for_check", "paused_scam_check", "fallback_form"]);
export const WITH_TEAM = new Set(["awaiting_callback"]);

/** Plain words for a send's state, the way a customer would read it in a list. */
export function plainState(s: string, loc: "en" | "es" = "en"): { text: string; kind: "good" | "warn" | "bad" | "idle" | "info" } {
  const en: Record<string, [string, "good" | "warn" | "bad" | "idle" | "info"]> = {
    scoring: ["Checking", "info"], held_for_check: ["Safety check", "warn"], paused_scam_check: ["Safety check", "warn"], fallback_form: ["Safety check", "warn"],
    awaiting_callback: ["Team will call you", "warn"], cooling_off: ["Cooling-off", "warn"], queued: ["Queued", "info"], signing: ["Sending", "info"],
    submitted: ["Sending", "info"], confirmed: ["Sent", "good"], blocked: ["Blocked", "bad"], failed: ["Failed", "bad"], cancelled: ["Cancelled", "idle"],
  };
  const es: Record<string, string> = {
    scoring: "Revisando", held_for_check: "Revisión", paused_scam_check: "Revisión", fallback_form: "Revisión", awaiting_callback: "Te llamaremos", cooling_off: "En espera",
    queued: "En cola", signing: "Enviando", submitted: "Enviando", confirmed: "Enviado", blocked: "Bloqueado", failed: "Fallido", cancelled: "Cancelado",
  };
  const [text, kind] = en[s] ?? [s.replaceAll("_", " "), "idle"];
  return { text: loc === "es" ? es[s] ?? text : text, kind };
}

export const heldNow = (sends: Send[] | undefined) => (sends ?? []).filter((s) => NEEDS_YOU.has(s.state) || WITH_TEAM.has(s.state));
