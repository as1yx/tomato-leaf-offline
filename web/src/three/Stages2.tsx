import { useEffect, useMemo, useRef, useState } from "react";
import { useFrame, useThree } from "@react-three/fiber";
import * as THREE from "three";

import type { ChannelSet } from "../lib/textures";
import { convolveSteps } from "../lib/convolve";

// ----------------------------------------------------- stage 4: pixels

// One InstancedMesh holds the whole pixel grid. The instance count is the
// number of cells of the chosen region, so the cost does not scale per pixel.
export function StagePixels({
  channels,
  phase,
  reduced,
}: {
  channels: ChannelSet;
  phase: number;
  reduced: boolean;
}) {
  const mesh = useRef<THREE.InstancedMesh>(null);
  const [offset, setOffset] = useState({ x: 0, y: 0 });
  const SIZE = 16;
  const CELL = 0.3;
  const count = SIZE * SIZE;
  const dummy = useMemo(() => new THREE.Object3D(), []);
  const color = useMemo(() => new THREE.Color(), []);

  // The window with the most contrast carries the most information, so the
  // demonstration picks it instead of a fixed corner.
  const base = useMemo(() => {
    let bestX = 96;
    let bestY = 96;
    let bestScore = -1;
    for (let y = 0; y <= 224 - SIZE; y += 4) {
      for (let x = 0; x <= 224 - SIZE; x += 4) {
        let sum = 0;
        let sumSq = 0;
        let n = 0;
        for (let j = 0; j < SIZE; j += 2) {
          for (let i = 0; i < SIZE; i += 2) {
            const v = channels.g[(y + j) * 224 + (x + i)];
            sum += v;
            sumSq += v * v;
            n += 1;
          }
        }
        const mean = sum / n;
        const variance = sumSq / n - mean * mean;
        if (variance > bestScore) {
          bestScore = variance;
          bestX = x;
          bestY = y;
        }
      }
    }
    return { x: bestX, y: bestY };
  }, [channels]);

  const region = useMemo(() => ({
    x: Math.max(0, Math.min(224 - SIZE, base.x + offset.x)),
    y: Math.max(0, Math.min(224 - SIZE, base.y + offset.y)),
  }), [base, offset]);

  useEffect(() => {
    const inst = mesh.current;
    if (!inst) {
      return;
    }
    let index = 0;
    for (let y = 0; y < SIZE; y += 1) {
      for (let x = 0; x < SIZE; x += 1) {
        const sx = Math.min(region.x + x, 223);
        const sy = Math.min(region.y + y, 223);
        const r = channels.r[sy * 224 + sx];
        const g = channels.g[sy * 224 + sx];
        const b = channels.b[sy * 224 + sx];
        // The height of the cell follows the brightness, so the grid shows
        // the relief of the leaf.
        const lum = (r * 0.3 + g * 0.6 + b * 0.1) / 255;
        dummy.position.set((x - SIZE / 2) * CELL, (SIZE / 2 - y) * CELL, lum * 0.22);
        dummy.scale.set(1, 1, 0.25 + lum * 1.9);
        dummy.updateMatrix();
        inst.setMatrixAt(index, dummy.matrix);
        color.setRGB(r / 255, g / 255, b / 255);
        inst.setColorAt(index, color);
        index += 1;
      }
    }
    inst.instanceMatrix.needsUpdate = true;
    if (inst.instanceColor) {
      inst.instanceColor.needsUpdate = true;
    }
  }, [channels, region, dummy, color, count]);

  useFrame((root) => {
    const inst = mesh.current;
    if (!inst || reduced) {
      return;
    }
    const t = Math.min(1, phase * 1.3);
    inst.rotation.y = Math.sin(root.clock.elapsedTime * 0.2) * 0.12 * t;
  });

  return (
    <group position={[0, 0.6, 0]}>
      <instancedMesh
        ref={mesh}
        args={[undefined, undefined, count]}
        castShadow
        onClick={(event) => {
          // Tapping the grid selects the neighbouring region.
          event.stopPropagation();
          const p = event.point;
          setOffset((prev) => ({
            x: Math.max(-120, Math.min(120, prev.x + Math.round(p.x))),
            y: Math.max(-120, Math.min(120, prev.y - Math.round(p.y))),
          }));
        }}
      >
        <boxGeometry args={[CELL * 0.92, CELL * 0.92, 0.1]} />
        <meshStandardMaterial roughness={0.9} metalness={0} />
      </instancedMesh>
    </group>
  );
}

// ----------------------------------------------------- stage 5: convolve

// The kernel slides over the input region. Every cell writes one product
// into the sum, the result lights up one cell of the output feature map.
export function StageConvolve({
  channels,
  phase,
}: {
  channels: ChannelSet;
  phase: number;
  reduced: boolean;
}) {
  const SIZE = 12;
  const CELL = 0.34;
  const inputRef = useRef<THREE.InstancedMesh>(null);
  const kernelRef = useRef<THREE.Group>(null);
  const outputRef = useRef<THREE.InstancedMesh>(null);
  const dummy = useMemo(() => new THREE.Object3D(), []);
  const color = useMemo(() => new THREE.Color(), []);
  const count = SIZE * SIZE;
  const outSize = SIZE - 2;
  const outCount = outSize * outSize;
  const [region] = useState({ x: 100, y: 100 });
  const steps = Math.floor(phase * (outCount + 3));

  // Fill the input grid with the real pixel values once.
  useEffect(() => {
    const inst = inputRef.current;
    if (!inst) {
      return;
    }
    let index = 0;
    for (let y = 0; y < SIZE; y += 1) {
      for (let x = 0; x < SIZE; x += 1) {
        const sx = Math.min(region.x + x, 223);
        const sy = Math.min(region.y + y, 223);
        const g = channels.g[sy * 224 + sx];
        dummy.position.set((x - SIZE / 2) * CELL, (SIZE / 2 - y) * CELL, 0);
        dummy.updateMatrix();
        inst.setMatrixAt(index, dummy.matrix);
        const v = g / 255;
        color.setRGB(v * 0.4, v, v * 0.6);
        inst.setColorAt(index, color);
        index += 1;
      }
    }
    inst.instanceMatrix.needsUpdate = true;
    if (inst.instanceColor) {
      inst.instanceColor.needsUpdate = true;
    }
  }, [channels, region, dummy, color, count]);

  // The output map lights up cell by cell as the kernel advances.
  useEffect(() => {
    const inst = outputRef.current;
    if (!inst) {
      return;
    }
    let index = 0;
    for (let oy = 0; oy < outSize; oy += 1) {
      for (let ox = 0; ox < outSize; ox += 1) {
        dummy.position.set((ox - outSize / 2) * CELL, (outSize / 2 - oy) * CELL, 0);
        dummy.updateMatrix();
        inst.setMatrixAt(index, dummy.matrix);
        if (index < steps) {
          // The teaching kernel on the real G values of this block.
          let sum = 0;
          for (let ky = 0; ky < 3; ky += 1) {
            for (let kx = 0; kx < 3; kx += 1) {
              const sx = Math.min(region.x + ox + kx, 223);
              const sy = Math.min(region.y + oy + ky, 223);
              sum += channels.g[sy * 224 + sx] * [-1, 0, 1][kx];
            }
          }
          const v = Math.max(0, Math.min(1, 0.5 + sum / 1600));
          color.setRGB(0.1 + v * 0.4, 0.25 + v * 0.7, 0.2 + v * 0.5);
        } else {
          color.setRGB(0.08, 0.14, 0.12);
        }
        inst.setColorAt(index, color);
        index += 1;
      }
    }
    inst.instanceMatrix.needsUpdate = true;
    if (inst.instanceColor) {
      inst.instanceColor.needsUpdate = true;
    }
  }, [channels, region, steps, dummy, color, outCount, outSize]);

  // Move the kernel over the current 3x3 block.
  useFrame(() => {
    const k = kernelRef.current;
    if (!k) {
      return;
    }
    const active = Math.min(steps, outCount - 1);
    const ox = active % outSize;
    const oy = Math.floor(active / outSize);
    const cx = (ox + 1 - SIZE / 2) * CELL;
    const cy = (SIZE / 2 - oy - 1) * CELL;
    k.position.x += (cx - k.position.x) * 0.2;
    k.position.y += (cy - k.position.y) * 0.2;
  });

  // The live numbers of the current block.
  const active = Math.min(steps, outCount - 1);
  const ox = active % outSize;
  const oy = Math.floor(active / outSize);
  const block = useMemo(() => {
    const rows: number[][] = [];
    for (let ky = 0; ky < 3; ky += 1) {
      const line: number[] = [];
      for (let kx = 0; kx < 3; kx += 1) {
        const sx = Math.min(region.x + ox + kx, 223);
        const sy = Math.min(region.y + oy + ky, 223);
        line.push(channels.g[sy * 224 + sx]);
      }
      rows.push(line);
    }
    return rows;
  }, [channels, region, ox, oy]);
  const detail = convolveSteps(block);
  const sum = detail[detail.length - 1]?.sum ?? 0;

  return (
    <group>
      <group position={[-2.6, 0.6, 0]}>
        <instancedMesh ref={inputRef} args={[undefined, undefined, count]} castShadow>
          <boxGeometry args={[CELL * 0.92, CELL * 0.92, 0.08]} />
          <meshStandardMaterial roughness={0.92} metalness={0} />
        </instancedMesh>
        <group ref={kernelRef} position={[0, 0, 0.3]}>
          <mesh castShadow>
            <boxGeometry args={[3 * CELL, 3 * CELL, 0.16]} />
            <meshStandardMaterial color="#c6f585" transparent opacity={0.35} roughness={0.4} metalness={0} />
          </mesh>
        </group>
      </group>
      <group position={[2.6, 0.6, 0]}>
        <instancedMesh ref={outputRef} args={[undefined, undefined, outCount]} castShadow>
          <boxGeometry args={[CELL * 0.92, CELL * 0.92, 0.12]} />
          <meshStandardMaterial roughness={0.9} metalness={0} />
        </instancedMesh>
      </group>
      {/* The equation floats as a small billboard in front of the scene. */}
      <EquationSprite block={block} sum={sum} position={[0, -1.6, 1.6]} />
    </group>
  );
}

function EquationSprite({
  block,
  sum,
  position,
}: {
  block: number[][];
  sum: number;
  position: [number, number, number];
}) {
  const texture = useMemo(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 512;
    canvas.height = 200;
    const ctx = canvas.getContext("2d");
    if (ctx) {
      ctx.fillStyle = "rgba(253,253,248,0.94)";
      ctx.fillRect(0, 0, 512, 200);
      ctx.fillStyle = "#103932";
      ctx.font = "700 30px Consolas, monospace";
      for (let y = 0; y < 3; y += 1) {
        for (let x = 0; x < 3; x += 1) {
          ctx.fillText(String(block[y][x]), 30 + x * 74, 52 + y * 52);
        }
      }
      ctx.fillStyle = "#08734f";
      ctx.font = "700 34px Consolas, monospace";
      ctx.fillText("Σ = " + sum, 300, 110);
    }
    const t = new THREE.CanvasTexture(canvas);
    t.colorSpace = THREE.SRGBColorSpace;
    return t;
  }, [block, sum]);
  useEffect(() => () => texture.dispose(), [texture]);
  return (
    <mesh position={position}>
      <planeGeometry args={[3.6, 1.4]} />
      <meshBasicMaterial map={texture} transparent />
    </mesh>
  );
}

// ----------------------------------------------------- stage 6: features

export function StageFeatures({
  channels,
  phase,
}: {
  channels: ChannelSet;
  phase: number;
  reduced: boolean;
}) {
  // The brightness of the thumbnail is normalised so that every layer
  // is readable, no matter how dark the leaf is.
  const thumbRange = useMemo(() => {
    let min = 255;
    let max = 0;
    for (let i = 0; i < channels.thumbSize * channels.thumbSize; i += 1) {
      const g = channels.thumb[i * 4 + 1];
      if (g < min) {
        min = g;
      }
      if (g > max) {
        max = g;
      }
    }
    return { min, span: Math.max(1, max - min) };
  }, [channels]);

  const layers = useMemo(() => {
    // 示意特征图：从真实缩略图逐层抽象，越往后越小越抽象。
    const defs = [
      { size: 56, depth: 0 },
      { size: 28, depth: 1 },
      { size: 14, depth: 2 },
      { size: 7, depth: 3 },
    ];
    return defs.map((def, index) => {
      const canvas = document.createElement("canvas");
      canvas.width = def.size;
      canvas.height = def.size;
      const ctx = canvas.getContext("2d");
      if (ctx) {
        const img = ctx.createImageData(def.size, def.size);
        const thumbSize = channels.thumbSize;
        for (let y = 0; y < def.size; y += 1) {
          for (let x = 0; x < def.size; x += 1) {
            const sx = Math.floor((x / def.size) * thumbSize);
            const sy = Math.floor((y / def.size) * thumbSize);
            const i = (sy * thumbSize + sx) * 4;
            const g = channels.thumb[i + 1];
            // 越深的层越抽象：用边缘能量着色。
            const nx = Math.min(sx + 1, thumbSize - 1);
            const edge = Math.abs(g - channels.thumb[(sy * thumbSize + nx) * 4 + 1]);
            const raw = Math.max(0, Math.min(1, (g - thumbRange.min) / thumbRange.span));
            // A gamma lifts the dark parts so that the structure is visible.
            const v = Math.pow(raw, 0.45);
            const heat = Math.min(1, edge / 18);
            img.data[i * 4] = Math.round(45 + v * 130 + heat * 70);
            img.data[i * 4 + 1] = Math.round(95 + v * 160);
            img.data[i * 4 + 2] = Math.round(75 + v * 140 + heat * 85);
            img.data[i * 4 + 3] = 255;
          }
        }
        ctx.putImageData(img, 0, 0);
      }
      const texture = new THREE.CanvasTexture(canvas);
      texture.colorSpace = THREE.SRGBColorSpace;
      return { texture, size: def.size, index };
    });
  }, [channels, thumbRange]);

  useEffect(() => () => {
    layers.forEach((layer) => layer.texture.dispose());
  }, [layers]);

  const shown = Math.max(1, Math.ceil(phase * layers.length));
  return (
    <group position={[0, 0.5, 0]}>
      {layers.slice(0, shown).map((layer, index) => {
        const world = 3.4 - index * 0.75;
        return (
          <mesh
            key={index}
            position={[0, 0, (index - (shown - 1) / 2) * 1.5]}
            castShadow
          >
            <boxGeometry args={[world, world, 0.1]} />
            <meshStandardMaterial map={layer.texture} roughness={0.9} metalness={0} />
          </mesh>
        );
      })}
    </group>
  );
}

// ------------------------------------------------------ stage 7: verdict

export function StageVerdict({
  p,
  q,
  label,
  phase,
}: {
  p: number;
  q: number | null;
  label: string;
  phase: number;
  reduced: boolean;
}) {
  const t = Math.min(1, phase * 1.5);
  const pHeight = Math.max(0.22, p * 3.4);
  const qHeight = q === null ? 0 : Math.max(0.22, q * 3.4);
  const thresholdHeight = 0.38 * 3.4;
  const qThresholdHeight = 0.5 * 3.4;
  const abnormal = p >= 0.38;
  const lesion = q !== null && q >= 0.5;
  const color = !abnormal ? "#2e7d4f" : lesion ? "#ac482b" : "#b4700d";
  return (
    <group position={[0, -1.1, 0]}>
      {/* 底座，让场景不空 */}
      <mesh position={[0, -0.05, 0]} receiveShadow>
        <boxGeometry args={[5.6, 0.1, 2.6]} />
        <meshStandardMaterial color="#dfe7d4" roughness={0.95} />
      </mesh>
      {/* 一级阈值横线，贯穿整个图 */}
      <mesh position={[0, thresholdHeight, 0]}>
        <boxGeometry args={[5.0, 0.035, 0.12]} />
        <meshBasicMaterial color="#ac482b" transparent opacity={0.85} />
      </mesh>
      {/* 一级分数柱 */}
      <mesh position={[-1.3, pHeight / 2, 0]} castShadow>
        <boxGeometry args={[0.9, pHeight * t, 0.9]} />
        <meshStandardMaterial color={abnormal ? "#ac482b" : "#2e7d4f"} roughness={0.65} />
      </mesh>
      <ScoreLabel text={"p = " + p.toFixed(4)} position={[-1.3, pHeight + 0.45, 0]} color={abnormal ? "#ac482b" : "#2e7d4f"} />
      {abnormal && (
        <>
          <mesh position={[1.3, qHeight / 2, 0]} castShadow>
            <boxGeometry args={[0.9, qHeight * t, 0.9]} />
            <meshStandardMaterial color={color} roughness={0.65} />
          </mesh>
          <ScoreLabel text={"q = " + (q === null ? "—" : q.toFixed(4))} position={[1.3, qHeight + 0.45, 0]} color={color} />
          <mesh position={[0, qThresholdHeight, 0]}>
            <boxGeometry args={[5.0, 0.035, 0.12]} />
            <meshBasicMaterial color="#b4700d" transparent opacity={0.85} />
          </mesh>
        </>
      )}
      <VerdictSprite p={p} q={q} label={label} color={color} />
    </group>
  );
}

// A small billboard that shows the value of one bar.
function ScoreLabel({
  text,
  position,
  color,
}: {
  text: string;
  position: [number, number, number];
  color: string;
}) {
  const { camera } = useThree();
  const texture = useMemo(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 320;
    canvas.height = 90;
    const ctx = canvas.getContext("2d");
    if (ctx) {
      ctx.fillStyle = "rgba(253,253,248,0.92)";
      ctx.fillRect(0, 0, 320, 90);
      ctx.fillStyle = color;
      ctx.font = "700 42px Consolas, monospace";
      ctx.fillText(text, 14, 60);
    }
    const t = new THREE.CanvasTexture(canvas);
    t.colorSpace = THREE.SRGBColorSpace;
    return t;
  }, [text, color]);
  useEffect(() => () => texture.dispose(), [texture]);
  const ref = useRef<THREE.Mesh>(null);
  useFrame(() => {
    if (ref.current) {
      ref.current.lookAt(camera.position);
    }
  });
  return (
    <mesh ref={ref} position={position}>
      <planeGeometry args={[2.0, 0.56]} />
      <meshBasicMaterial map={texture} transparent />
    </mesh>
  );
}

function VerdictSprite({ p, q, label, color }: { p: number; q: number | null; label: string; color: string }) {
  const names: Record<string, string> = { healthy: "健康", wilt: "枯萎", lesion: "病变" };
  const texture = useMemo(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 640;
    canvas.height = 200;
    const ctx = canvas.getContext("2d");
    if (ctx) {
      ctx.fillStyle = "rgba(253,253,248,0.95)";
      ctx.fillRect(0, 0, 640, 200);
      ctx.fillStyle = color;
      ctx.font = "700 64px Microsoft YaHei, sans-serif";
      ctx.fillText(names[label] ?? label, 30, 92);
      ctx.fillStyle = "#103932";
      ctx.font = "28px Consolas, monospace";
      ctx.fillText("p = " + p.toFixed(6), 30, 150);
      if (q !== null) {
        ctx.fillText("q = " + q.toFixed(6), 330, 150);
      }
    }
    const t = new THREE.CanvasTexture(canvas);
    t.colorSpace = THREE.SRGBColorSpace;
    return t;
  }, [p, q, label, color]);
  useEffect(() => () => texture.dispose(), [texture]);
  const { camera } = useThree();
  const ref = useRef<THREE.Mesh>(null);
  useFrame(() => {
    if (ref.current) {
      ref.current.lookAt(camera.position);
    }
  });
  return (
    <mesh ref={ref} position={[0, 3.2, 0]}>
      <planeGeometry args={[5.6, 1.75]} />
      <meshBasicMaterial map={texture} transparent />
    </mesh>
  );
}
