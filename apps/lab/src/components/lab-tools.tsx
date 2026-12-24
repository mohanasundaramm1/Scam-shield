"use client";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { api, unwrap } from "@/lib/api";
import { pickLabAddress, setNewDevice, useNewDevice } from "@/lib/lab-flags";
import { WrenchIcon } from "./icons";

/** Everything that exists only because this is a test environment. Closed by default; the customer screens stay clean. */
export function LabTools({ open, onClose, customer }: { open: boolean; onClose: () => void; customer: boolean }) {
  const newDevice = useNewDevice();
  const addrs = useQuery({ queryKey: ["lab-addresses"], enabled: open && customer, queryFn: async () => unwrap(await api.GET("/v1/lab/addresses")).addresses });
  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50" role="dialog" aria-label="Lab tools">
      <button aria-label="Close lab tools" className="absolute inset-0 bg-black/50" onClick={onClose} />
      <aside className="absolute inset-y-0 right-0 flex w-full max-w-sm flex-col gap-5 overflow-y-auto border-l border-line bg-surface p-5">
        <header className="flex items-center justify-between">
          <h2 className="flex items-center gap-2 font-semibold"><WrenchIcon />Lab tools</h2>
          <button onClick={onClose} className="rounded-lg px-2 py-1 text-sm text-muted hover:text-ink">Close</button>
        </header>
        <p className="text-sm text-muted">Test environment only. None of this exists in the real product.</p>
        <Link href="/" onClick={onClose} className="rounded-xl border border-line-strong px-4 py-3 text-sm hover:bg-ink/5">Switch role or pick another situation →</Link>
        {customer && (
          <>
            <label className="flex items-start gap-3 rounded-xl border border-line p-3 text-sm">
              <input type="checkbox" className="mt-0.5 h-4 w-4 accent-[var(--accent)]" checked={newDevice} onChange={(e) => setNewDevice(e.target.checked)} />
              <span><span className="font-medium">Pretend this device is new</span><span className="block text-muted">The next send is marked as coming from an unknown device.</span></span>
            </label>
            <section>
              <h3 className="eyebrow mb-2">Lab addresses</h3>
              <p className="mb-2 text-xs text-muted">Tap one to paste it into the send form.</p>
              <ul className="grid gap-1.5">
                {addrs.data?.map((a) => (
                  <li key={a.address}>
                    <button onClick={() => { pickLabAddress(a.address); onClose(); }} className="glow w-full rounded-xl border border-line px-3 py-2 text-left text-sm">
                      <span className="block font-medium">{a.label} <span className="text-xs font-normal text-muted">· {a.kyt_risk} risk</span></span>
                      <span className="mono block truncate text-xs text-muted">{a.address}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </section>
            <p className="text-xs text-muted">Prices, 24h changes and charts are sample data.</p>
          </>
        )}
      </aside>
    </div>
  );
}
