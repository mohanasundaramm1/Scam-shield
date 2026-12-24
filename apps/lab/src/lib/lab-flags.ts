"use client";
import { useEffect, useState } from "react";

/** Test-only switches kept out of the customer screens. They live in the Lab tools drawer. */
export function useNewDevice() {
  const [v, setV] = useState(false);
  useEffect(() => {
    setV(window.localStorage.getItem("lab:newDevice") === "1");
    const on = () => setV(window.localStorage.getItem("lab:newDevice") === "1");
    window.addEventListener("lab:flags", on);
    return () => window.removeEventListener("lab:flags", on);
  }, []);
  return v;
}
export function setNewDevice(on: boolean) {
  window.localStorage.setItem("lab:newDevice", on ? "1" : "0");
  window.dispatchEvent(new Event("lab:flags"));
}
export const pickLabAddress = (address: string) => window.dispatchEvent(new CustomEvent("lab:address", { detail: address }));
