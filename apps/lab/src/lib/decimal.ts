// Money is a decimal string end to end. These helpers do exact arithmetic with BigInt; no floats anywhere.
const SCALE = 18;
const ONE = 10n ** BigInt(SCALE);

export const DECIMALS = { BTC: 8, ETH: 18, USDC: 6 } as const;
export type Asset = keyof typeof DECIMALS;

/** The same pattern the contract uses for amounts: no sign, no exponent, no leading zeros. */
export const AMOUNT_PATTERN = /^(?:0|[1-9][0-9]*)(?:\.[0-9]{1,18})?$/;

export function parse(s: string): bigint | null {
  if (!/^-?[0-9]+(\.[0-9]+)?$/.test(s)) return null;
  const neg = s.startsWith("-");
  const [i = "0", f = ""] = s.replace("-", "").split(".");
  if (f.length > SCALE) return null;
  const v = BigInt(i) * ONE + BigInt(f.padEnd(SCALE, "0"));
  return neg ? -v : v;
}

export function fmt(v: bigint, places: number): string {
  const neg = v < 0n;
  const a = neg ? -v : v;
  const drop = 10n ** BigInt(SCALE - places);
  const rounded = (a + drop / 2n) / drop;
  const s = rounded.toString().padStart(places + 1, "0");
  const whole = s.slice(0, s.length - places);
  const frac = places ? "." + s.slice(s.length - places) : "";
  return (neg ? "-" : "") + whole + frac;
}

/** amount x (rateUsd / rateAmount), as a 2-place USD string. */
export function usdEstimate(amount: string, rateAmount: string, rateUsd: string): string | null {
  const a = parse(amount), ra = parse(rateAmount), ru = parse(rateUsd);
  if (a === null || ra === null || ru === null || ra === 0n) return null;
  return fmt((a * ru) / ra, 2);
}

export type AmountCheck = "ok" | "empty" | "format" | "precision" | "zero" | "over_balance";

export function checkAmount(amount: string, asset: Asset, balance: string): AmountCheck {
  if (amount === "") return "empty";
  if (!AMOUNT_PATTERN.test(amount)) return "format";
  const places = amount.split(".")[1]?.length ?? 0;
  if (places > DECIMALS[asset]) return "precision";
  const a = parse(amount), b = parse(balance);
  if (a === null || a === 0n) return "zero";
  if (b === null || a > b) return "over_balance";
  return "ok";
}
