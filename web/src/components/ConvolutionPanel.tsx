import { useCallback, useEffect, useRef, useState } from "react";

import {
  SELF_CHECKS,
  TEACHING_KERNEL,
  convolveBlock,
  convolveSteps,
  neighbourhood,
  type CellStep,
} from "../lib/convolve";

interface ConvolutionPanelProps {
  imageUrl: string;
  playing: boolean;
  replayToken: number;
}

type Channel = "R" | "G" | "B";

/**
 * Shows one channel of the model input and explains the convolution
 * principle with the teaching kernel. The values come from the same 224x224
 * tensor that the model receives, but the result is a teaching illustration
 * and not an activation of the real network.
 */
export function ConvolutionPanel({ imageUrl, playing, replayToken }: ConvolutionPanelProps) {
  const displayRef = useRef<HTMLCanvasElement | null>(null);
  const outputRef = useRef<HTMLCanvasElement | null>(null);
  const planes = useRef<Record<Channel, Uint8ClampedArray> | null>(null);
  const outputs = useRef<Float32Array | null>(null);
  const [channel, setChannel] = useState<Channel>("R");
  const [selected, setSelected] = useState<{ x: number; y: number } | null>(null);
  const [block, setBlock] = useState<number[][] | null>(null);
  const [stepIndex, setStepIndex] = useState(-1);
  const [written, setWritten] = useState<{ x: number; y: number; value: number } | null>(null);

  // Load the channel planes once from the model input image.
  useEffect(() => {
    let cancelled = false;
    const image = new Image();
    image.onload = () => {
      if (cancelled) {
        return;
      }
      const canvas = document.createElement("canvas");
      canvas.width = 224;
      canvas.height = 224;
      const ctx = canvas.getContext("2d", { willReadFrequently: true });
      if (!ctx) {
        return;
      }
      ctx.drawImage(image, 0, 0, 224, 224);
      const data = ctx.getImageData(0, 0, 224, 224).data;
      const r = new Uint8ClampedArray(224 * 224);
      const g = new Uint8ClampedArray(224 * 224);
      const b = new Uint8ClampedArray(224 * 224);
      for (let i = 0; i < 224 * 224; i += 1) {
        r[i] = data[i * 4];
        g[i] = data[i * 4 + 1];
        b[i] = data[i * 4 + 2];
      }
      planes.current = { R: r, G: g, B: b };
      outputs.current = new Float32Array(222 * 222);
      const display = displayRef.current;
      if (display) {
        display.width = 224;
        display.height = 224;
        const dctx = display.getContext("2d");
        dctx?.drawImage(image, 0, 0, 224, 224);
      }
      const output = outputRef.current;
      if (output) {
        output.width = 222;
        output.height = 222;
        const octx = output.getContext("2d");
        if (octx) {
          octx.fillStyle = "#0d2b25";
          octx.fillRect(0, 0, 222, 222);
        }
      }
      setSelected((prev) => prev ?? { x: 112, y: 112 });
    };
    image.src = imageUrl;
    return () => {
      cancelled = true;
    };
  }, [imageUrl]);

  // Compute the neighbourhood of the selected pixel.
  useEffect(() => {
    if (!selected || !planes.current) {
      setBlock(null);
      return;
    }
    setBlock(neighbourhood(planes.current[channel], 224, selected.x, selected.y));
    setStepIndex(-1);
    setWritten(null);
  }, [selected, channel, planes.current]);

  // Play the nine multiplication steps.
  useEffect(() => {
    if (!block || !playing) {
      return;
    }
    const steps = convolveSteps(block);
    if (stepIndex >= steps.length - 1) {
      return;
    }
    const timer = window.setTimeout(() => {
      setStepIndex((prev) => prev + 1);
    }, 520);
    return () => window.clearTimeout(timer);
  }, [block, playing, stepIndex]);

  // Restart the animation when the presenter replays.
  useEffect(() => {
    setStepIndex(-1);
    setWritten(null);
    if (outputs.current) {
      outputs.current.fill(0);
    }
    const output = outputRef.current;
    const octx = output?.getContext("2d");
    if (octx && output) {
      octx.fillStyle = "#0d2b25";
      octx.fillRect(0, 0, output.width, output.height);
    }
  }, [replayToken]);

  // Write the finished value into the 222x222 output grid.
  useEffect(() => {
    if (!block || !selected || stepIndex < 0 || !outputs.current || !outputRef.current) {
      return;
    }
    const steps = convolveSteps(block);
    if (stepIndex < steps.length - 1) {
      return;
    }
    const value = steps[steps.length - 1].sum;
    const ox = selected.x - 1;
    const oy = selected.y - 1;
    if (ox < 0 || oy < 0 || ox > 221 || oy > 221) {
      return;
    }
    outputs.current[oy * 222 + ox] = value;
    const ctx = outputRef.current.getContext("2d");
    if (ctx) {
      const shade = Math.min(255, Math.max(0, 128 + value / 4));
      ctx.fillStyle = "rgb(" + Math.round(shade * 0.4) + "," + Math.round(shade) + "," + Math.round(shade * 0.6) + ")";
      ctx.fillRect(ox, oy, 1, 1);
    }
    setWritten({ x: ox, y: oy, value });
  }, [block, selected, stepIndex]);

  const onCanvasClick = useCallback(
    (event: React.MouseEvent<HTMLCanvasElement>) => {
      const canvas = displayRef.current;
      if (!canvas) {
        return;
      }
      const rect = canvas.getBoundingClientRect();
      const x = Math.floor(((event.clientX - rect.left) / rect.width) * 224);
      const y = Math.floor(((event.clientY - rect.top) / rect.height) * 224);
      if (x < 0 || y < 0 || x > 223 || y > 223) {
        return;
      }
      setSelected({ x, y });
    },
    [],
  );

  const steps = block ? convolveSteps(block) : [];
  const current: CellStep | null = stepIndex >= 0 ? steps[stepIndex] ?? null : null;
  const pixelValue =
    selected && planes.current ? planes.current[channel][selected.y * 224 + selected.x] : null;

  return (
    <div className="conv">
      <div className="conv-input">
        <canvas
          ref={displayRef}
          width={224}
          height={224}
          onClick={onCanvasClick}
          aria-label="模型输入的 224×224 通道图，点击选择像素"
        />
        <p className="hint">点击图上任意像素查看坐标与 3×3 邻域</p>
        <div className="channel-picker">
          {(["R", "G", "B"] as Channel[]).map((key) => (
            <button
              key={key}
              type="button"
              className={channel === key ? "chip active" : "chip"}
              onClick={() => setChannel(key)}
            >
              {key}
            </button>
          ))}
        </div>
        {selected && (
          <p className="coord">
            坐标 (x={selected.x}, y={selected.y}) · {channel} 通道 = {pixelValue ?? "—"}
          </p>
        )}
      </div>

      <div className="conv-detail">
        <h4>卷积原理示意</h4>
        <p className="hint">
          教学核每行为 [−1,0,1]，步长 1，无填充，因此 224×224 输入对应 222×222 输出。下列数值为教学演示，
          不是真实网络的中间激活。
        </p>
        <div className="kernel-row">
          <div>
            <span className="caption">教学核</span>
            <table className="matrix kernel">
              <tbody>
                {TEACHING_KERNEL.map((row, r) => (
                  <tr key={r}>
                    {row.map((cell, c) => (
                      <td
                        key={c}
                        className={
                          current && current.row === r && current.col === c ? "hit" : ""
                        }
                      >
                        {cell}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div>
            <span className="caption">3×3 邻域</span>
            <table className="matrix block">
              <tbody>
                {(block ?? [[0, 0, 0], [0, 0, 0], [0, 0, 0]]).map((row, r) => (
                  <tr key={r}>
                    {row.map((cell, c) => (
                      <td
                        key={c}
                        className={
                          current && current.row === r && current.col === c ? "hit" : ""
                        }
                      >
                        {cell}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="conv-equation">
            {current ? (
              <>
                <p>
                  {current.value} × {current.weight} = {current.product}
                </p>
                <p>
                  累计 = {current.sum}
                </p>
              </>
            ) : (
              <p className="hint">等待选择像素</p>
            )}
            {written && (
              <p className="written">
                写入输出 ({written.x}, {written.y}) = {written.value}
              </p>
            )}
          </div>
        </div>
        <div className="conv-output">
          <span className="caption">222 × 222 输出</span>
          <canvas ref={outputRef} width={222} height={222} aria-label="卷积输出网格" />
        </div>
        <div className="self-check">
          <span className="caption">自检</span>
          {SELF_CHECKS.map((check) => {
            const value = convolveBlock(check.block);
            return (
              <p key={check.name}>
                {check.name} → {value}
                <span className={value === check.expected ? "ok" : "bad"}>
                  {value === check.expected ? "符合预期 " + check.expected : "不符合预期 " + check.expected}
                </span>
              </p>
            );
          })}
        </div>
      </div>
    </div>
  );
}
