// Teaching convolution used by the demonstration window.
//
// The kernel has three rows of [-1, 0, 1], the stride is one and there is no
// padding, so a 224x224 input produces a 222x222 output. This is a teaching
// illustration of the principle, not an activation of the real network.

export type Kernel = readonly (readonly number[])[];

/** The teaching kernel: every row is [-1, 0, 1]. */
export const TEACHING_KERNEL: Kernel = [
  [-1, 0, 1],
  [-1, 0, 1],
  [-1, 0, 1],
];

/** Side length of the output for a 224x224 input. */
export const OUTPUT_SIZE = 222;

/** One multiplication of the teaching convolution. */
export interface CellStep {
  /** Row inside the 3x3 neighbourhood. */
  row: number;
  /** Column inside the 3x3 neighbourhood. */
  col: number;
  /** Source pixel value. */
  value: number;
  /** Kernel weight. */
  weight: number;
  /** Product of value and weight. */
  product: number;
  /** Running sum after this cell. */
  sum: number;
}

/**
 * Convolution of a 3x3 block with the teaching kernel.
 *
 * The block is read row wise and every kernel row is multiplied with the
 * matching block row.
 */
export function convolveBlock(block: readonly (readonly number[])[]): number {
  let sum = 0;
  for (let row = 0; row < 3; row += 1) {
    for (let col = 0; col < 3; col += 1) {
      sum += block[row][col] * TEACHING_KERNEL[row][col];
    }
  }
  return sum;
}

/**
 * Step by step multiplication of a 3x3 block with the teaching kernel.
 */
export function convolveSteps(block: readonly (readonly number[])[]): CellStep[] {
  const steps: CellStep[] = [];
  let sum = 0;
  for (let row = 0; row < 3; row += 1) {
    for (let col = 0; col < 3; col += 1) {
      const value = block[row][col];
      const weight = TEACHING_KERNEL[row][col];
      const product = value * weight;
      sum += product;
      steps.push({ row, col, value, weight, product, sum });
    }
  }
  return steps;
}

/** The two self checks of the demonstration. */
export interface SelfCheck {
  name: string;
  block: readonly (readonly number[])[];
  expected: number;
}

/** Self checks: a constant block gives 0, three rows of [1,2,3] give 6. */
export const SELF_CHECKS: SelfCheck[] = [
  {
    name: "常量块",
    block: [
      [7, 7, 7],
      [7, 7, 7],
      [7, 7, 7],
    ],
    expected: 0,
  },
  {
    name: "三行均为 [1,2,3]",
    block: [
      [1, 2, 3],
      [1, 2, 3],
      [1, 2, 3],
    ],
    expected: 6,
  },
];

/**
 * Reads the 3x3 neighbourhood of a pixel from a channel plane.
 */
export function neighbourhood(
  plane: Uint8ClampedArray,
  stride: number,
  x: number,
  y: number,
): number[][] {
  const block: number[][] = [];
  for (let row = 0; row < 3; row += 1) {
    const line: number[] = [];
    for (let col = 0; col < 3; col += 1) {
      const py = Math.min(Math.max(y - 1 + row, 0), 255);
      const px = Math.min(Math.max(x - 1 + col, 0), 255);
      line.push(plane[py * stride + px]);
    }
    block.push(line);
  }
  return block;
}

/** Softmax of two logits, the second one is the score of the positive class. */
export function softmax2(a: number, b: number): number {
  const peak = Math.max(a, b);
  const e0 = Math.exp(a - peak);
  const e1 = Math.exp(b - peak);
  return e1 / (e0 + e1);
}
