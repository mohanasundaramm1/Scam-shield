import createClient from "openapi-fetch";
import type { components, paths } from "@/api/schema";

export type Schemas = components["schemas"];
export type Send = Schemas["Send"];
export type Message = Schemas["Message"];
export type Me = Schemas["Me"];
export type Persona = Schemas["Persona"];

let csrf = "";
export const setCsrf = (token: string) => {
  csrf = token;
};

/** The one typed client. Requests go to /api/*, which Next proxies to the backend (same origin, so the session cookie works). */
export const api = createClient<paths>({ baseUrl: "/api", credentials: "include" });
api.use({
  onRequest({ request }) {
    if (csrf && request.method !== "GET" && request.method !== "HEAD") request.headers.set("X-CSRF-Token", csrf);
    return request;
  },
});

/** A fresh idempotency key (the contract wants 16 to 64 characters). */
export const idempotencyKey = () => `lab-${crypto.randomUUID()}`;

/** Unwrap an openapi-fetch result: return data or throw the server's error code. */
export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
  }
}

export function unwrap<T>(res: { data?: T; error?: unknown; response: Response }): T {
  if (res.response.ok) return res.data as T; // 204 responses have no body
  const e = (res.error ?? {}) as { code?: string; message?: string };
  throw new ApiError(res.response.status, e.code ?? "unknown", e.message ?? "request failed");
}
