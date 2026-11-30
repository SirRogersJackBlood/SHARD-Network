// Formatting helpers. Amounts stay BigInt end to end so 18-decimal values never lose precision.

export const DECIMALS = 18n;
const UNIT = 10n ** DECIMALS;

export function toBase(shrd: number | string): bigint {
  const [whole, frac = ""] = String(shrd).split(".");
  const fracPadded = (frac + "0".repeat(Number(DECIMALS))).slice(0, Number(DECIMALS));
  return BigInt(whole) * UNIT + BigInt(fracPadded || "0");
}

/** "12345678900000000000000" -> "12,345.6789" (trims trailing zeros, max `places` decimals). */
export function formatShrd(base: string | bigint, places = 4): string {
  const v = typeof base === "bigint" ? base : BigInt(base);
  const neg = v < 0n;
  const abs = neg ? -v : v;
  const whole = abs / UNIT;
  const frac = abs % UNIT;
  const wholeStr = whole.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  let fracStr = frac.toString().padStart(Number(DECIMALS), "0").slice(0, places).replace(/0+$/, "");
  if (fracStr) fracStr = "." + fracStr;
  return (neg ? "-" : "") + wholeStr + fracStr;
}

export function sumBase(values: (string | bigint)[]): bigint {
  return values.reduce<bigint>((a, b) => a + (typeof b === "bigint" ? b : BigInt(b)), 0n);
}

export function pct(x: number, digits = 1): string {
  return `${(x * 100).toFixed(digits)}%`;
}

export function shortAddress(a: string): string {
  return a.length > 12 ? `${a.slice(0, 6)}…${a.slice(-4)}` : a;
}

export function daysUntil(iso: string, now = new Date()): number {
  return Math.max(0, Math.ceil((new Date(iso).getTime() - now.getTime()) / 86_400_000));
}
