import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { AssistantPanel } from "../components/AssistantPanel";

import {
  connectBoard,
  disconnectBoard,
  fetchSamples,
  inferFile,
  inferSample,
  listDevices,
  newRequestId,
  type BoardResultEvent,
  type BoardState,
  type InferResult,
  type SampleInfo,
} from "../lib/api";

type Source = "idle" | "camera" | "image" | "board";

interface Metrics {
  fps: number | null;
  inferPerSecond: number | null;
  level1: number | null;
  level2: number | null;
}

const EMPTY_METRICS: Metrics = { fps: null, inferPerSecond: null, level1: null, level2: null };
const WINDOW_SECONDS = 5;

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

export function LiveView() {
  const [source, setSource] = useState<Source>("idle");
  const [devices, setDevices] = useState<MediaDeviceInfo[]>([]);
  const [deviceId, setDeviceId] = useState("");
  const [continuous, setContinuous] = useState(false);
  const [result, setResult] = useState<InferResult | null>(null);
  const [boardResult, setBoardResult] = useState<BoardResultEvent | null>(null);
  const [boardState, setBoardState] = useState<BoardState | null>(null);
  const [boardFrame, setBoardFrame] = useState<string | null>(null);
  const [samples, setSamples] = useState<SampleInfo[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [metrics, setMetrics] = useState<Metrics>(EMPTY_METRICS);
  const [scoreHistory, setScoreHistory] = useState<number[]>([]);
  // The picture that is currently recognised, shown in the stage.
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);

  const videoRef = useRef<HTMLVideoElement | null>(null);
  // Object URLs of local files must be released again.
  const previewObjectRef = useRef<string | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const eventRef = useRef<EventSource | null>(null);
  const generationRef = useRef(0);
  const inFlightRef = useRef(false);
  const pendingRef = useRef<Blob | null>(null);
  const latestRequestRef = useRef<string | null>(null);
  const displayedRef = useRef<number[]>([]);
  const inferenceRef = useRef<number[]>([]);
  const level1Ref = useRef<number[]>([]);
  const level2Ref = useRef<number[]>([]);

  useEffect(() => {
    fetchSamples()
      .then(setSamples)
      .catch((err: Error) => setError(err.message));
  }, []);

  // Show the picture that is recognised in the stage. A local file is
  // kept as an object URL, a packaged sample uses its own address.
  const showPreview = useCallback((url: string | null) => {
    if (previewObjectRef.current) {
      URL.revokeObjectURL(previewObjectRef.current);
      previewObjectRef.current = null;
    }
    setPreviewUrl(url);
  }, []);

  // Reset everything when the source changes.
  const changeSource = useCallback((next: Source) => {
    generationRef.current += 1;
    inFlightRef.current = false;
    pendingRef.current = null;
    latestRequestRef.current = null;
    streamRef.current?.getTracks().forEach((track) => track.stop());
    streamRef.current = null;
    if (videoRef.current) {
      videoRef.current.srcObject = null;
    }
    eventRef.current?.close();
    eventRef.current = null;
    if (previewObjectRef.current) {
      URL.revokeObjectURL(previewObjectRef.current);
      previewObjectRef.current = null;
    }
    setPreviewUrl(null);
    setSource(next);
    setResult(null);
    setBoardResult(null);
    setBoardFrame(null);
    setBoardState(null);
    setContinuous(false);
    setMetrics(EMPTY_METRICS);
    setScoreHistory([]);
    displayedRef.current = [];
    inferenceRef.current = [];
    level1Ref.current = [];
    level2Ref.current = [];
    setError(null);
    setNotice(null);
  }, []);

  // Count the frames that the browser really presented.
  useEffect(() => {
    const video = videoRef.current;
    if (!video || typeof video.requestVideoFrameCallback !== "function") {
      return;
    }
    let handle = 0;
    const onFrame: VideoFrameRequestCallback = () => {
      displayedRef.current.push(Date.now());
      handle = video.requestVideoFrameCallback(onFrame);
    };
    handle = video.requestVideoFrameCallback(onFrame);
    return () => {
      if (handle) {
        video.cancelVideoFrameCallback(handle);
      }
    };
  }, [source]);

  // Rebuild the metrics of the last five seconds.
  useEffect(() => {
    const timer = window.setInterval(() => {
      const now = Date.now();
      const limit = now - WINDOW_SECONDS * 1000;
      const within = (list: number[]) => list.filter((t) => t >= limit);
      const displayed = within(displayedRef.current);
      const inferences = within(inferenceRef.current);
      const level1 = within(level1Ref.current);
      const level2 = within(level2Ref.current);
      setMetrics({
        fps: displayed.length ? displayed.length / WINDOW_SECONDS : null,
        inferPerSecond: inferences.length ? inferences.length / WINDOW_SECONDS : null,
        level1: level1.length ? level1.length : null,
        level2: level2.length ? level2.length : null,
      });
    }, 1000);
    return () => window.clearInterval(timer);
  }, []);

  const captureBlob = useCallback(async (): Promise<Blob | null> => {
    const video = videoRef.current;
    if (!video || video.videoWidth === 0) {
      return null;
    }
    const canvas = document.createElement("canvas");
    canvas.width = video.videoWidth;
    canvas.height = video.videoHeight;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      return null;
    }
    ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
    return new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", 0.92));
  }, []);

  const submit = useCallback(async (blob: Blob) => {
    if (inFlightRef.current) {
      return;
    }
    inFlightRef.current = true;
    const generation = generationRef.current;
    const requestId = newRequestId();
    latestRequestRef.current = requestId;
    try {
      const response = await inferFile(blob, requestId);
      if (generation !== generationRef.current || latestRequestRef.current !== requestId) {
        return;
      }
      setResult(response);
      setScoreHistory((history) => [...history.slice(-29), response.unhealthy]);
      const now = Date.now();
      inferenceRef.current.push(now);
      level1Ref.current.push(now);
      if (response.lesion !== null) {
        level2Ref.current.push(now);
      }
    } catch (err) {
      if (generation === generationRef.current) {
        setError((err as Error).message);
      }
    } finally {
      inFlightRef.current = false;
      const next = pendingRef.current;
      pendingRef.current = null;
      if (next && generation === generationRef.current) {
        void submit(next);
      }
    }
  }, []);

  // Continuous recognition: only one request is in flight, the newest frame
  // replaces the waiting one.
  useEffect(() => {
    if (source !== "camera" || !continuous) {
      return;
    }
    let cancelled = false;
    const loop = async () => {
      while (!cancelled) {
        const blob = await captureBlob();
        if (cancelled) {
          return;
        }
        if (!blob) {
          await delay(120);
          continue;
        }
        if (inFlightRef.current) {
          pendingRef.current = blob;
        } else {
          void submit(blob);
        }
        await delay(120);
      }
    };
    void loop();
    return () => {
      cancelled = true;
    };
  }, [source, continuous, captureBlob, submit]);

  const requestCamera = useCallback(async () => {
    setError(null);
    try {
      const constraints: MediaStreamConstraints = {
        video: deviceId ? { deviceId: { exact: deviceId } } : true,
        audio: false,
      };
      const stream = await navigator.mediaDevices.getUserMedia(constraints);
      // changeSource() stops the tracks of whatever stream streamRef still
      // points at, so the new stream may only be handed over afterwards.
      // Assigning it before that would release the camera again at once.
      changeSource("camera");
      streamRef.current = stream;
      if (videoRef.current) {
        videoRef.current.srcObject = stream;
        await videoRef.current.play();
      }
      const list = await navigator.mediaDevices.enumerateDevices();
      const cameras = list.filter((item) => item.kind === "videoinput");
      setDevices(cameras);
      if (!deviceId && cameras.length > 0) {
        setDeviceId(cameras[0].deviceId);
      }
    } catch (err) {
      const message = (err as Error).name === "NotAllowedError"
        ? "摄像头未授权，请在浏览器中允许访问后重试"
        : (err as Error).message;
      setError(message);
    }
  }, [deviceId, changeSource]);

  const singleShot = useCallback(async () => {
    const blob = await captureBlob();
    if (!blob) {
      setError("没有可用的画面");
      return;
    }
    await submit(blob);
  }, [captureBlob, submit]);

  const stopAll = useCallback(() => {
    changeSource("idle");
  }, [changeSource]);

  const runSample = useCallback(async (sample: SampleInfo) => {
    changeSource("image");
    showPreview(sample.imageUrl);
    try {
      const response = await inferSample(sample.id, newRequestId());
      setResult(response);
      setScoreHistory([response.unhealthy]);
      inferenceRef.current.push(Date.now());
      level1Ref.current.push(Date.now());
      if (response.lesion !== null) {
        level2Ref.current.push(Date.now());
      }
    } catch (err) {
      setError((err as Error).message);
    }
  }, [changeSource, showPreview]);

  const runLocalFile = useCallback(async (file: File) => {
    changeSource("image");
    const objectUrl = URL.createObjectURL(file);
    showPreview(objectUrl);
    previewObjectRef.current = objectUrl;
    try {
      const response = await inferFile(file, newRequestId());
      setResult(response);
      setScoreHistory([response.unhealthy]);
      inferenceRef.current.push(Date.now());
      level1Ref.current.push(Date.now());
      if (response.lesion !== null) {
        level2Ref.current.push(Date.now());
      }
    } catch (err) {
      setError((err as Error).message);
    }
  }, [changeSource]);

  const attachBoard = useCallback(async (mode: "attach" | "start") => {
    setError(null);
    setNotice(null);
    try {
      const devices = await listDevices();
      if (devices.length === 0) {
        changeSource("board");
        setBoardState({ state: "idle", port: "", detail: "未连接：没有检测到 K230D 开发板", startedByUs: false, boardImage: false });
        return;
      }
      const state = await connectBoard(devices[0].Port, mode);
      changeSource("board");
      setBoardState(state);
      const events = new EventSource("/api/v1/k230/stream");
      eventRef.current = events;
      events.addEventListener("status", (event) => {
        setBoardState(JSON.parse((event as MessageEvent).data) as BoardState);
      });
      events.addEventListener("frame", (event) => {
        const payload = JSON.parse((event as MessageEvent).data) as { frame: string };
        setBoardFrame(payload.frame);
        displayedRef.current.push(Date.now());
      });
      events.addEventListener("result", (event) => {
        const payload = JSON.parse((event as MessageEvent).data) as BoardResultEvent;
        setBoardResult(payload);
        if (payload.fresh) {
          inferenceRef.current.push(Date.now());
          level1Ref.current.push(Date.now());
          if (payload.lesion !== null) {
            level2Ref.current.push(Date.now());
          }
        }
        if (payload.unhealthy !== null) {
          setScoreHistory((history) => [...history.slice(-29), payload.unhealthy as number]);
        }
      });
      events.onerror = () => {
        setNotice("开发板数据流中断，可重新连接");
      };
    } catch (err) {
      const apiError = err as { code?: string; message?: string };
      if (apiError.code === "board_busy") {
        setNotice(apiError.message ?? "开发板正在运行程序");
      } else {
        setError(apiError.message ?? "连接开发板失败");
      }
    }
  }, [changeSource]);

  const releaseBoard = useCallback(async () => {
    eventRef.current?.close();
    eventRef.current = null;
    try {
      await disconnectBoard();
    } catch {
      // the board may already be gone
    }
    changeSource("idle");
  }, [changeSource]);

  useEffect(() => {
    return () => {
      streamRef.current?.getTracks().forEach((track) => track.stop());
      eventRef.current?.close();
      if (previewObjectRef.current) {
        URL.revokeObjectURL(previewObjectRef.current);
        previewObjectRef.current = null;
      }
    };
  }, []);

  const active = source === "camera" ? result : source === "image" ? result : boardResult;
  const label = active?.label ?? "";
  const labelName = { healthy: "健康", wilt: "枯萎", lesion: "病变", unhealthy: "异常 · 细分失败" }[label] ?? "等待识别";
  const engine = source === "board" ? "k230-kpu (板端 UINT8 双模型)" : "onnx-cpu (电脑 ONNX Runtime)";
  const hitCategory = source === "board" ? "板端两级判定" : active ? (active.lesion !== null ? "二级：异常细分" : "一级：健康初筛") : "—";

  const sparkline = useMemo(() => scoreHistory, [scoreHistory]);

  return (
    <div className="live">
      <div className="live-stage">
        <video ref={videoRef} className={source === "camera" ? "video show" : "video"} playsInline muted />
        {source === "board" && boardFrame && (
          <img className="board-frame" src={"data:image/jpeg;base64," + boardFrame} alt="K230D 实时画面" />
        )}
        {source === "idle" && (
          <div className="placeholder">
            <p>请选择识别来源</p>
            <p className="hint">外接摄像头需要点击授权；开发板画面由板端镜头采集并回传。</p>
          </div>
        )}
        {source === "image" && previewUrl && (
          <img className="live-frame" src={previewUrl} alt="正在识别的叶片" />
        )}
        {source === "image" && !previewUrl && <div className="placeholder"><p>等待识别结果</p></div>}
      </div>

      <aside className="live-side">
        <h2>实时识别</h2>
        <div className="kv">
          <div><span>来源</span><b>{SOURCE_NAMES[source]}</b></div>
          <div><span>引擎</span><b>{engine}</b></div>
          <div><span>判定</span><b className={label === "healthy" ? "ok" : "bad"}>{labelName}</b></div>
          <div><span>命中类别</span><b>{hitCategory}</b></div>
          <div><span>一级异常分数</span><b>{formatScore(active?.unhealthy)}</b></div>
          <div><span>二级病变分数</span><b>{formatScore(active?.lesion)}</b></div>
          <div>
            <span>耗时</span>
            <b>{active && active.elapsedMs !== null ? active.elapsedMs.toFixed(1) + " ms" : "—"}</b>
          </div>
          <div>
            <span>结果时间</span>
            <b>{"resultTime" in (active ?? {}) ? String((active as BoardResultEvent).resultTime) : "—"}</b>
          </div>
        </div>

        <div className="perf">
          <span className="caption">近 5 秒性能</span>
          <div className="kv small">
            <div><span>展示帧率</span><b>{formatRate(metrics.fps)}</b></div>
            <div><span>新推理/秒</span><b>{formatRate(metrics.inferPerSecond)}</b></div>
            <div><span>一级调用</span><b>{formatRate(metrics.level1)}</b></div>
            <div><span>二级调用</span><b>{formatRate(metrics.level2)}</b></div>
          </div>
          <Sparkline values={sparkline} />
        </div>

        <div className="source-picker">
          <span className="caption">来源</span>
          <div className="buttons">
            <button type="button" className={source === "camera" ? "chip active" : "chip"} onClick={requestCamera}>
              摄像头
            </button>
            <button type="button" className={source === "image" ? "chip active" : "chip"} onClick={() => changeSource("image")}>
              图片
            </button>
            <button type="button" className={source === "board" ? "chip active" : "chip"} onClick={() => changeSource("board")}>
              开发板
            </button>
          </div>
        </div>

        {source === "camera" && (
          <div className="controls">
            {devices.length > 0 && (
              <label>
                <span>设备</span>
                <select value={deviceId} onChange={(event) => setDeviceId(event.target.value)}>
                  {devices.map((device, index) => (
                    <option key={device.deviceId} value={device.deviceId}>
                      {device.label || "摄像头 " + (index + 1)}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <div className="buttons">
              <button type="button" className="primary" onClick={() => void singleShot()}>单拍</button>
              <button
                type="button"
                className={continuous ? "chip active" : "chip"}
                onClick={() => setContinuous((value) => !value)}
              >
                {continuous ? "停止连续" : "连续识别"}
              </button>
              <button type="button" className="chip" onClick={stopAll}>停止</button>
            </div>
          </div>
        )}

        {source === "image" && (
          <div className="controls">
            <label className="file">
              <span>本地图片（JPEG / PNG）</span>
              <input
                type="file"
                accept="image/jpeg,image/png"
                onChange={(event) => {
                  const file = event.target.files?.[0];
                  if (file) {
                    void runLocalFile(file);
                  }
                }}
              />
            </label>
            <div className="buttons">
              {samples.map((sample) => (
                <button key={sample.id} type="button" className="chip" onClick={() => void runSample(sample)}>
                  {sample.name}
                </button>
              ))}
            </div>
            <p className="hint">内置样例同样会真正执行 ONNX 推理，不按文件名返回答案。</p>
          </div>
        )}

        {source === "board" && (
          <div className="controls">
            <div className="buttons">
              <button type="button" className="primary" onClick={() => void attachBoard("attach")}>
                连接已运行的镜像
              </button>
              <button type="button" className="chip" onClick={() => void attachBoard("start")}>
                启动本次临时会话
              </button>
              <button type="button" className="chip" onClick={() => void releaseBoard()}>断开</button>
            </div>
            <p className="hint">
              {boardState?.detail ?? "未连接：没有检测到 K230D 开发板"}
            </p>
            <p className="hint">
              画面与分数均由板端采集并判定，电脑端不再对回传画面重复分类。
            </p>
          </div>
        )}

        {error && <p className="notice error">{error}</p>}
        {notice && <p className="notice">{notice}</p>}
      </aside>

      <AssistantPanel variant="float" />
    </div>
  );
}

const SOURCE_NAMES: Record<Source, string> = {
  idle: "未选择",
  camera: "外接摄像头",
  image: "本地图片",
  board: "K230D 开发板",
};

function formatScore(value: number | null | undefined): string {
  return value === null || value === undefined ? "—" : value.toFixed(6);
}

function formatRate(value: number | null): string {
  return value === null ? "—" : value.toFixed(1);
}

function Sparkline({ values }: { values: number[] }) {
  if (values.length < 2) {
    return <div className="sparkline empty">等待数据</div>;
  }
  const width = 240;
  const height = 56;
  const max = 1;
  const points = values
    .map((value, index) => {
      const x = (index / (values.length - 1)) * width;
      const y = height - Math.min(value, max) * height;
      return x.toFixed(1) + "," + y.toFixed(1);
    })
    .join(" ");
  const thresholdY = height - 0.38 * height;
  return (
    <svg className="sparkline" viewBox={"0 0 " + width + " " + height} role="img" aria-label="异常分数走势">
      <line x1="0" y1={thresholdY} x2={width} y2={thresholdY} className="threshold" />
      <polyline points={points} className="line" />
    </svg>
  );
}
