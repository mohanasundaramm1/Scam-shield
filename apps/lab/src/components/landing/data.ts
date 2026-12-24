/** Everything on the landing page that looks like a live number is SAMPLE data from this file. The page says so. */
export const AGENTS = [
  { id: "phish", name: "Phishing URL Sentinel", what: "Checks the site asking you to sign", ms: 38 },
  { id: "audit", name: "Smart Contract Auditor", what: "Reads what the contract can do", ms: 64 },
  { id: "drain", name: "Wallet Drainer Interceptor", what: "Spots unlimited approvals and sweeps", ms: 47 },
  { id: "honey", name: "Honeypot Detector", what: "Tests whether you could ever sell", ms: 83 },
] as const;

export const FEED = [
  { addr: "0x7a3F…c91e", kind: "Address poisoning", ago: "12s" },
  { addr: "0xB21d…04aA", kind: "Fake airdrop claim", ago: "41s" },
  { addr: "0x9c05…e7D2", kind: "Unlimited USDC approval", ago: "1m" },
  { addr: "tb1qk8…z3wq", kind: "Romance-scam payee", ago: "2m" },
  { addr: "0x31eE…5b08", kind: "Wallet drainer kit", ago: "3m" },
  { addr: "0xD4a9…77F1", kind: "Honeypot token", ago: "5m" },
  { addr: "0x08cB…a1e6", kind: "Lookalike dApp URL", ago: "6m" },
  { addr: "0xE6f2…3d90", kind: "Permit phishing", ago: "9m" },
];

export const CHAINS = [
  { name: "Ethereum Sepolia", short: "ETH", live: true, hue: "#8b9cf7" },
  { name: "Bitcoin testnet", short: "BTC", live: true, hue: "#f7931a" },
  { name: "Base", short: "BASE", live: false, hue: "#3b82f6" },
  { name: "Solana", short: "SOL", live: false, hue: "#14f195" },
  { name: "Arbitrum", short: "ARB", live: false, hue: "#28a0f0" },
  { name: "Polygon", short: "POL", live: false, hue: "#8247e5" },
];

export type Verdict = { level: "safe" | "caution" | "danger"; score: number; findings: { agent: string; ok: boolean; text: string }[] };

/** A deterministic, offline, pattern-based demo. It calls no network and knows nothing real about the input. */
export function simulateScan(raw: string): Verdict {
  const v = raw.trim();
  const url = /^(https?:\/\/)?[^\s/]+\.[a-z]{2,}(\/|$)/i.test(v) && !/^0x/i.test(v);
  const evm = /^0x[0-9a-fA-F]{40}$/.test(v);
  const btc = /^(tb1|bc1|[mn123])[a-zA-Z0-9]{24,70}$/.test(v);
  const f: Verdict["findings"] = [];
  if (!evm && !btc && !url) {
    return { level: "caution", score: 50, findings: [{ agent: "Input check", ok: false, text: "That is not an address, token contract or URL the demo understands." }] };
  }
  if (url) {
    const host = (v.replace(/^https?:\/\//i, "").split("/")[0] ?? "").toLowerCase();
    const lookalike = /(uniswapp|metamsk|opensea-|claim|airdrop|free-?mint|wallet-?connect-?(verify|sync)|xn--)/.test(host);
    const risky = /\.(xyz|top|click|gq|tk|ru)$/.test(host);
    f.push({ agent: "Phishing URL Sentinel", ok: !lookalike, text: lookalike ? `${host} imitates a known brand or promises a claim` : "No lookalike pattern in the domain" });
    f.push({ agent: "Wallet Drainer Interceptor", ok: !(lookalike && risky), text: lookalike && risky ? "Cheap domain plus a claim page: a common drainer setup" : "No drainer signature in the host name" });
    f.push({ agent: "Smart Contract Auditor", ok: true, text: "No contract to read from a URL alone" });
    f.push({ agent: "Honeypot Detector", ok: true, text: "Not a token" });
    const bad = f.filter((x) => !x.ok).length;
    return { level: bad ? "danger" : risky ? "caution" : "safe", score: bad ? 12 : risky ? 58 : 91, findings: f };
  }
  const h = [...v.toLowerCase()].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7);
  const poisoned = /(0000|1111|dead|beef)/i.test(v);
  const unlimited = h % 5 === 0;
  f.push({ agent: "Phishing URL Sentinel", ok: true, text: "Not a URL" });
  f.push({ agent: "Smart Contract Auditor", ok: !unlimited, text: unlimited ? "Requests an unlimited token approval (sample finding)" : "No unusual permissions found (sample finding)" });
  f.push({ agent: "Wallet Drainer Interceptor", ok: !poisoned, text: poisoned ? "Vanity pattern typical of address-poisoning lookalikes" : "No sweep pattern found" });
  f.push({ agent: "Honeypot Detector", ok: evm ? h % 7 !== 0 : true, text: evm && h % 7 === 0 ? "Sell simulation reverted (sample finding)" : "Sell path looks open (sample finding)" });
  const bad = f.filter((x) => !x.ok).length;
  return { level: bad >= 2 ? "danger" : bad === 1 ? "caution" : "safe", score: bad >= 2 ? 9 : bad === 1 ? 47 : 94, findings: f };
}
