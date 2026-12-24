/** Dummy market data for the test environment. Prices and changes are invented and static. */
export const MARKET: Record<string, { name: string; price: number; change24h: number; spark: number[] }> = {
  BTC: { name: "Bitcoin", price: 94950, change24h: 1.84, spark: [41, 43, 42, 46, 45, 49, 48, 52, 51, 55, 54, 58] },
  ETH: { name: "Ethereum", price: 3420, change24h: -0.62, spark: [58, 56, 57, 53, 54, 51, 52, 50, 51, 48, 49, 47] },
  USDC: { name: "USD Coin", price: 1, change24h: 0.01, spark: [50, 50, 51, 50, 50, 50, 51, 50, 50, 50, 50, 50] },
};
export const usd = (n: number) => n.toLocaleString("en-US", { style: "currency", currency: "USD" });
/** Trim long decimals for display only. The exact amount is still what is sent and recorded. */
export const shortAmount = (a: string, max = 6) => { const [i, d = ""] = a.split("."); const t = d.slice(0, max).replace(/0+$/, ""); return t ? `${i}.${t}` : i; };
export function sparkPath(v: number[], w = 80, h = 28) {
  const lo = Math.min(...v), hi = Math.max(...v), r = hi - lo < 3 ? 1e6 : hi - lo;
  return v.map((y, i) => `${i ? "L" : "M"}${((i / (v.length - 1)) * w).toFixed(1)} ${(h - ((y - lo) / r) * (h - 4) - 2).toFixed(1)}`).join(" ");
}
