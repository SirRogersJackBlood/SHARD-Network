import { test } from "node:test";
import assert from "node:assert/strict";
import { daysUntil, formatShrd, pct, shortAddress, sumBase, toBase } from "./format.ts";

test("toBase and formatShrd round-trip 18-decimal amounts", () => {
  assert.equal(toBase(10000), 10_000n * 10n ** 18n);
  assert.equal(toBase("0.000000000000000001"), 1n);
  assert.equal(formatShrd(toBase(10000)), "10,000");
  assert.equal(formatShrd(toBase("12345.6789")), "12,345.6789");
  assert.equal(formatShrd(toBase("1.23456789"), 4), "1.2345");
  assert.equal(formatShrd(0n), "0");
  assert.equal(formatShrd(-toBase(5)), "-5");
});

test("sumBase adds without precision loss", () => {
  const big = "999999999999999999999999999";
  assert.equal(sumBase([big, "1"]), 1000000000000000000000000000n);
});

test("small helpers", () => {
  assert.equal(pct(0.9567), "95.7%");
  assert.equal(shortAddress("0x1234567890abcdef1234"), "0x1234…1234");
  assert.equal(daysUntil("2026-12-31T00:00:00Z", new Date("2026-12-01T00:00:00Z")), 30);
  assert.equal(daysUntil("2020-01-01T00:00:00Z"), 0);
});
