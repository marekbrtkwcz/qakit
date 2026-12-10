import { describe, expect, test } from "vitest";
import { applyDiscount } from "../src/pricing.js";

describe("applyDiscount", () => {
  test.each([
    { amount: 1000, percent: 0, expected: 1000 },
    { amount: 1000, percent: 15, expected: 850 },
    { amount: 999, percent: 10, expected: 899 },
    { amount: 1000, percent: 100, expected: 0 },
  ])("applies $percent% discount to $amount cents -> $expected", ({ amount, percent, expected }) => {
    expect(applyDiscount(amount, percent)).toBe(expected);
  });

  test.each([
    { amount: -1, percent: 10, error: /amountCents/ },
    { amount: 10.5, percent: 10, error: /amountCents/ },
    { amount: 1000, percent: -5, error: /percent/ },
    { amount: 1000, percent: 101, error: /percent/ },
  ])("rejects invalid inputs (amount=$amount, percent=$percent)", ({ amount, percent, error }) => {
    expect(() => applyDiscount(amount, percent)).toThrow(error);
  });
});
