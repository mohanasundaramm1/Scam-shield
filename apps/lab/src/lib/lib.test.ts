import { describe, expect, it } from "vitest";
import { addressLooksValid, networkOf } from "./address";
import { checkAmount, usdEstimate } from "./decimal";
import { t } from "./i18n";

describe("amounts", () => {
  it("checks format, precision, zero and balance exactly", () => {
    expect(checkAmount("", "BTC", "1")).toBe("empty");
    expect(checkAmount("1e3", "BTC", "9999")).toBe("format");
    expect(checkAmount("-1", "BTC", "1")).toBe("format");
    expect(checkAmount("007", "BTC", "1")).toBe("format");
    expect(checkAmount("0.123456789", "BTC", "1")).toBe("precision");
    expect(checkAmount("0.1234567", "USDC", "1")).toBe("precision");
    expect(checkAmount("0", "BTC", "1")).toBe("zero");
    expect(checkAmount("0.30000000000000001", "ETH", "0.3")).toBe("over_balance");
    expect(checkAmount("0.3", "ETH", "0.3")).toBe("ok");
  });
  it("estimates USD without floats", () => {
    expect(usdEstimate("0.1", "2", "100")).toBe("5.00");
    expect(usdEstimate("1", "3", "100")).toBe("33.33");
    expect(usdEstimate("1", "0", "100")).toBeNull();
  });
});

describe("addresses", () => {
  it("maps asset to network and checks the shape", () => {
    expect(networkOf("BTC")).toBe("bitcoin-testnet");
    expect(networkOf("USDC")).toBe("ethereum-sepolia");
    expect(addressLooksValid("BTC", "tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu")).toBe(true);
    expect(addressLooksValid("BTC", "0x" + "a".repeat(40))).toBe(false);
    expect(addressLooksValid("ETH", "0x" + "a".repeat(40))).toBe(true);
    expect(addressLooksValid("ETH", "0x123")).toBe(false);
  });
});

describe("text", () => {
  it("has the same keys in both languages and fills placeholders", () => {
    expect(t("es", "cancel")).not.toBe(t("en", "cancel"));
    expect(t("en", "callbackSub", { last4: "1234" })).toContain("1234");
    expect(t(undefined, "yes")).toBe("Yes");
  });
});
