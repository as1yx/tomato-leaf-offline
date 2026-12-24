import assert from "node:assert/strict";
import test from "node:test";

import { SELF_CHECKS, convolveBlock, convolveSteps, softmax2 } from "./convolve.ts";

test("常量块的结果是 0", () => {
  const check = SELF_CHECKS[0];
  assert.equal(convolveBlock(check.block), check.expected);
});

test("三行均为 [1,2,3] 的块结果是 6", () => {
  const check = SELF_CHECKS[1];
  assert.equal(convolveBlock(check.block), check.expected);
});

test("逐格累加的结果与整块结果一致", () => {
  for (const check of SELF_CHECKS) {
    const steps = convolveSteps(check.block);
    assert.equal(steps.length, 9);
    assert.equal(steps[steps.length - 1].sum, check.expected);
    assert.equal(steps.reduce((acc, step) => acc + step.product, 0), check.expected);
  }
});

test("softmax 使用第二项作为异常分数", () => {
  const p = softmax2(-1.2656419277191162, 1.3325437307357788);
  assert.ok(Math.abs(p - 0.9307447204003491) < 1e-9);
});
