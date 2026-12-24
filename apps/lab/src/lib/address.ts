import type { Asset } from "./decimal";

export const networkOf = (asset: Asset) => (asset === "BTC" ? "bitcoin-testnet" : "ethereum-sepolia") as "bitcoin-testnet" | "ethereum-sepolia";

/** A shape check only. The server and the address screening decide the rest. */
export function addressLooksValid(asset: Asset, addr: string): boolean {
  if (asset === "BTC") return /^(tb1|[mn2])[a-zA-Z0-9]{24,70}$/.test(addr);
  return /^0x[0-9a-fA-F]{40}$/.test(addr);
}
