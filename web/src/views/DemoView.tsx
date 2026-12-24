import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Canvas } from "@react-three/fiber";

import { AssistantPanel } from "../components/AssistantPanel";
import { fetchSamples, type SampleInfo } from "../lib/api";
import { softmax2 } from "../lib/convolve";
import { loadChannels, releaseChannels, type ChannelSet } from "../lib/textures";
import { STAGE_COUNT, STAGE_TITLES, STAGE_TEXT } from "../lib/stages";
import { CameraRig, Floor, Lighting, StageLabel, useOrbit } from "../three/Scene";
import { StageOriginal, StageCrop, StageChannels, StageStack } from "../three/Stages1";
import { StagePixels, StageConvolve, StageFeatures, StageVerdict } from "../three/Stages2";

const STAGE_MS = 7200;

function useReducedMotion(): boolean {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    const query = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setReduced(query.matches);
    update();
    query.addEventListener("change", update);
    return () => query.removeEventListener("change", update);
  }, []);
  return reduced;
}

export function DemoView() {
  const [samples, setSamples] = useState<SampleInfo[]>([]);
  const [sampleId, setSampleId] = useState("healthy");
  const [channels, setChannels] = useState<ChannelSet | null>(null);
  const [stage, setStage] = useState(0);
  const [phase, setPhase] = useState(0);
  const [playing, setPlaying] = useState(true);
  const [focused, setFocused] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const reduced = useReducedMotion();

  const stageRef = useRef(0);
  const phaseRef = useRef(0);
  const playingRef = useRef(true);
  const pausedByUser = useRef(0);

  const pause = useCallback(() => {
    // Any interaction pauses the auto play for a while.
    pausedByUser.current = Date.now();
  }, []);

  const orbit = useOrbit(pause);

  useEffect(() => {
    let cancelled = false;
    fetchSamples()
      .then((list) => {
        if (!cancelled) {
          setSamples(list);
        }
      })
      .catch((err: Error) => {
        if (!cancelled) {
          setError(err.message);
        }
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const sample = useMemo(
    () => samples.find((item) => item.id === sampleId) ?? samples[0],
    [samples, sampleId],
  );

  // Load the real channel textures of the current sample and release the old ones.
  useEffect(() => {
    if (!sample) {
      return;
    }
    let cancelled = false;
    let current: ChannelSet | null = null;
    loadChannels(sample.cropUrl)
      .then((set) => {
        if (cancelled) {
          releaseChannels(set);
          return;
        }
        current = set;
        setChannels((previous) => {
          releaseChannels(previous);
          return set;
        });
      })
      .catch((err: Error) => {
        if (!cancelled) {
          setError(err.message);
        }
      });
    return () => {
      cancelled = true;
      releaseChannels(current);
    };
  }, [sample?.id, sample?.cropUrl]);

  // Auto play advances the stages.
  useEffect(() => {
    if (reduced) {
      return;
    }
    let raf = 0;
    let last = performance.now();
    const tick = (now: number) => {
      const delta = now - last;
      last = now;
      const recentlyPaused = Date.now() - pausedByUser.current < 5000;
      if (playingRef.current && !recentlyPaused) {
        phaseRef.current += delta / STAGE_MS;
        if (phaseRef.current >= 1) {
          phaseRef.current = 0;
          if (stageRef.current < STAGE_COUNT - 1) {
            stageRef.current += 1;
            setStage(stageRef.current);
            setFocused(null);
          } else {
            playingRef.current = false;
            setPlaying(false);
          }
        }
        setPhase(phaseRef.current);
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [reduced]);

  const goToStage = useCallback((next: number) => {
    const clamped = Math.max(0, Math.min(STAGE_COUNT - 1, next));
    stageRef.current = clamped;
    phaseRef.current = 0;
    setStage(clamped);
    setPhase(0);
    setFocused(null);
  }, []);

  const selectSample = useCallback((next: string) => {
    setSampleId(next);
    stageRef.current = 0;
    phaseRef.current = 0;
    setStage(0);
    setPhase(0);
    setFocused(null);
    playingRef.current = true;
    setPlaying(true);
  }, []);

  const togglePlay = useCallback(() => {
    playingRef.current = !playingRef.current;
    setPlaying(playingRef.current);
    if (playingRef.current) {
      pausedByUser.current = 0;
    }
  }, []);

  const replay = useCallback(() => {
    stageRef.current = 0;
    phaseRef.current = 0;
    setStage(0);
    setPhase(0);
    setFocused(null);
    playingRef.current = true;
    setPlaying(true);
  }, []);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA")) {
        return;
      }
      if (event.key === "1" || event.key === "2" || event.key === "3") {
        selectSample(["healthy", "wilt", "lesion"][Number(event.key) - 1]);
        return;
      }
      if (event.key === "ArrowRight") {
        goToStage(stageRef.current + 1);
        return;
      }
      if (event.key === "ArrowLeft") {
        goToStage(stageRef.current - 1);
        return;
      }
      if (event.key === " ") {
        event.preventDefault();
        togglePlay();
        return;
      }
      if (event.key === "r" || event.key === "R") {
        replay();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [goToStage, selectSample, replay, togglePlay]);

  const openLive = () => {
    const opened = window.open("/live", "_blank");
    if (!opened) {
      window.location.href = "/live";
    }
  };

  if (error) {
    return <div className="notice error">无法读取样例数据：{error}</div>;
  }
  if (!sample) {
    return <div className="notice">正在读取样例数据…</div>;
  }

  const logits1 = sample.logits[0] ?? [0, 0];
  const p = softmax2(logits1[0], logits1[1]);
  const abnormal = p >= 0.38;
  const logits2 = abnormal ? sample.logits[1] ?? null : null;
  const q = logits2 ? softmax2(logits2[0], logits2[1]) : null;
  const label = abnormal ? (q !== null && q >= 0.5 ? "lesion" : "wilt") : "healthy";

  return (
    <div className="d3-root">
      <div className="d3-canvas" {...orbit.handlers}>
        <Canvas
          key={sample.id}
          shadows="percentage"
          dpr={[1, 2]}
          gl={{ preserveDrawingBuffer: true, antialias: true }}
          camera={{ position: [7, 5, 10], fov: 42 }}
          onPointerMissed={() => setFocused(null)}
        >
          <color attach="background" args={["#f6f6ed"]} />
          <fog attach="fog" args={["#f6f6ed", 18, 40]} />
          <Lighting />
          <Floor />
          <CameraRig orbit={orbit} focus={focused} reduced={reduced} />
          {channels && stage === 0 && (
            <StageOriginal channels={channels} onTap={setFocused} focused={focused} reduced={reduced} />
          )}
          {channels && stage === 1 && (
            <StageCrop channels={channels} onTap={setFocused} focused={focused} phase={phase} reduced={reduced} />
          )}
          {channels && stage === 2 && (
            <StageChannels channels={channels} onTap={setFocused} focused={focused} reduced={reduced} />
          )}
          {channels && stage === 3 && (
            <StageStack channels={channels} onTap={setFocused} focused={focused} phase={phase} reduced={reduced} />
          )}
          {channels && stage === 4 && <StagePixels channels={channels} phase={phase} reduced={reduced} />}
          {channels && stage === 5 && <StageConvolve channels={channels} phase={phase} reduced={reduced} />}
          {channels && stage === 6 && <StageFeatures channels={channels} phase={phase} reduced={reduced} />}
          {stage === 7 && <StageVerdict p={p} q={q} label={label} phase={phase} reduced={reduced} />}
          <StageLabel title={STAGE_TITLES[stage]} subtitle={STAGE_TEXT[stage]} />
        </Canvas>
      </div>

      <header className="d3-head">
        <div>
          <p className="eyebrow">样例回放 · 三维演示</p>
          <h1>{sample.name}</h1>
        </div>
        <div className="d3-actions">
          {(["healthy", "wilt", "lesion"] as const).map((id, index) => (
            <button
              key={id}
              type="button"
              className={sampleId === id ? "chip active" : "chip"}
              onClick={() => selectSample(id)}
            >
              {index + 1} · {id === "healthy" ? "健康" : id === "wilt" ? "枯萎" : "病变"}
            </button>
          ))}
          <button type="button" className="chip" onClick={togglePlay}>
            {playing ? "暂停" : "继续"}
          </button>
          <button type="button" className="chip" onClick={replay}>
            重播
          </button>
          <button type="button" className="chip" onClick={() => orbit.reset()}>
            复位视角
          </button>
        </div>
      </header>

      <nav className="d3-stages" aria-label="阶段">
        {STAGE_TITLES.map((title, index) => (
          <button
            key={title}
            type="button"
            className={index === stage ? "d3-dot active" : "d3-dot"}
            onClick={() => goToStage(index)}
            aria-label={"阶段 " + (index + 1) + " " + title}
            title={(index + 1) + " · " + title}
          >
            <span>{index + 1}</span>
            {title}
          </button>
        ))}
      </nav>

      <aside className="d3-side">
        <h3>{STAGE_TITLES[stage]}</h3>
        <p>{STAGE_TEXT[stage]}</p>
        <div className="kv">
          <div>
            <span>当前样例</span>
            <b>{sample.name}</b>
          </div>
          <div>
            <span>回放 p</span>
            <b>{p.toFixed(6)}</b>
          </div>
          <div>
            <span>回放 q</span>
            <b>{q === null ? "—" : q.toFixed(6)}</b>
          </div>
        </div>
        <div className="progress">
          <i style={{ width: Math.round(phase * 100) + "%" }} />
        </div>
        {stage === 7 && (
          <button type="button" className="primary" onClick={openLive}>
            打开实时识别
          </button>
        )}
        <p className="hint">
          拖动旋转 · 滚轮缩放 · 触摸拖动/捏合 · 点击图层聚焦 · 空格暂停 · R 重播
        </p>
      </aside>

      <AssistantPanel variant="float" stage={stage} sample={sampleId} />
    </div>
  );
}
