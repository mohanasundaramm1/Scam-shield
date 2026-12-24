import type { ReactNode, SVGProps } from "react";

const I = ({ children, size = 20, ...p }: SVGProps<SVGSVGElement> & { size?: number; children: ReactNode }) => (
  <svg aria-hidden width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" {...p}>{children}</svg>
);
type P = { size?: number; className?: string };
export const HomeIcon = (p: P) => <I {...p}><path d="M3.5 10.5 12 4l8.5 6.5V20a1 1 0 0 1-1 1h-4.5v-6h-6v6H4.5a1 1 0 0 1-1-1v-9.5Z" /></I>;
export const SendIcon = (p: P) => <I {...p}><path d="M12 19V5m0 0-6 6m6-6 6 6" /></I>;
export const ReceiveIcon = (p: P) => <I {...p}><path d="M12 5v14m0 0-6-6m6 6 6-6" /></I>;
export const BuyIcon = (p: P) => <I {...p}><path d="M12 5v14M5 12h14" /></I>;
export const SwapIcon = (p: P) => <I {...p}><path d="M7 4 3.5 7.5 7 11M3.5 7.5h14M17 13l3.5 3.5L17 20m3.5-3.5h-14" /></I>;
export const ActivityIcon = (p: P) => <I {...p}><path d="M3 12h4l3-8 4 16 3-8h4" /></I>;
export const UserIcon = (p: P) => <I {...p}><circle cx="12" cy="8" r="3.6" /><path d="M4.5 20c.8-3.6 3.8-5.5 7.5-5.5s6.7 1.9 7.5 5.5" /></I>;
export const BellIcon = (p: P) => <I {...p}><path d="M6 17V11a6 6 0 1 1 12 0v6l1.5 2h-15L6 17Zm4 4h4" /></I>;
export const SearchIcon = (p: P) => <I {...p}><circle cx="11" cy="11" r="6.5" /><path d="m20 20-4.2-4.2" /></I>;
export const ShieldIcon = (p: P) => <I {...p}><path d="M12 2.8 4.8 5.6v5.6c0 4.4 3 7.9 7.2 9.8 4.2-1.9 7.2-5.4 7.2-9.8V5.6L12 2.8Z" /><path d="m8.8 12 2.4 2.4 4-4.2" /></I>;
export const SunIcon = (p: P) => <I {...p}><circle cx="12" cy="12" r="4" /><path d="M12 3v2m0 14v2M3 12h2m14 0h2M5.6 5.6 7 7m10 10 1.4 1.4M18.4 5.6 17 7M7 17l-1.4 1.4" /></I>;
export const MoonIcon = (p: P) => <I {...p}><path d="M20 14.5A8 8 0 0 1 9.5 4 8 8 0 1 0 20 14.5Z" /></I>;
export const ClockIcon = (p: P) => <I {...p}><circle cx="12" cy="12" r="8.5" /><path d="M12 7.5V12l3 2" /></I>;
export const CheckIcon = (p: P) => <I {...p}><path d="m5 12.5 4.5 4.5L19 7.5" /></I>;
export const ChevronRight = (p: P) => <I {...p}><path d="m9 6 6 6-6 6" /></I>;
export const ChevronLeft = (p: P) => <I {...p}><path d="m15 6-6 6 6 6" /></I>;
export const InfoIcon = (p: P) => <I {...p}><circle cx="12" cy="12" r="8.5" /><path d="M12 11v5m0-8.2v.1" /></I>;
export const WrenchIcon = (p: P) => <I {...p}><path d="M14.5 6.5a4 4 0 0 0 4.9 4.9l-8.2 8.2a2.1 2.1 0 0 1-3-3l8.2-8.2a4 4 0 0 0-1.9-1.9Z" /></I>;
export const LockIcon = (p: P) => <I {...p}><rect x="5" y="10.5" width="14" height="10" rx="2" /><path d="M8 10.5V8a4 4 0 0 1 8 0v2.5" /></I>;
export const CopyIcon = (p: P) => <I {...p}><rect x="8.5" y="8.5" width="11" height="11" rx="2" /><path d="M15.5 8.5V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v7.5a2 2 0 0 0 2 2h2.5" /></I>;
export const PhoneIcon = (p: P) => <I {...p}><path d="M6.5 3.5h3l1.5 4-2 1.3a11 11 0 0 0 5.2 5.2l1.3-2 4 1.5v3a2 2 0 0 1-2.2 2A16.5 16.5 0 0 1 4.5 5.7a2 2 0 0 1 2-2.2Z" /></I>;

const COIN: Record<string, [string, string]> = { BTC: ["#f7931a", "₿"], ETH: ["#627eea", "Ξ"], USDC: ["#2775ca", "$"] };
/** Dummy coin badge: coloured circle with the symbol. */
export const Coin = ({ asset, size = 36 }: { asset: string; size?: number }) => {
  const [bg, sym] = COIN[asset] ?? ["#71717a", asset.slice(0, 1)];
  return <span aria-hidden className="grid shrink-0 place-items-center rounded-full font-semibold text-white" style={{ width: size, height: size, background: bg, fontSize: size * 0.45 }}>{sym}</span>;
};
