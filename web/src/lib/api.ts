// Thin client for the local API of the Go server.

export interface SampleInfo {
  id: string;
  name: string;
  label: string;
  imageUrl: string;
  cropUrl: string;
  replay: boolean;
  unhealthy: number;
  lesion: number | null;
  logits: number[][];
  inputSha256: string;
}

export interface InferResult {
  requestId: string;
  source: string;
  engine: string;
  label: string;
  labelName: string;
  unhealthy: number;
  lesion: number | null;
  healthy: number;
  fresh: boolean;
  elapsedMs: number;
  inputSha256: string;
}

export interface BoardDevice {
  Port: string;
  VID: number;
  PID: number;
}

export interface BoardState {
  state: string;
  port: string;
  detail: string;
  startedByUs: boolean;
  boardImage: boolean;
}

export interface BoardResultEvent {
  source: string;
  engine: string;
  label: string;
  unhealthy: number | null;
  lesion: number | null;
  fresh: boolean;
  elapsedMs: number | null;
  frame: number;
  healthRuns: number;
  symptomRuns: number;
  resultTime: string;
  frameTime: string | null;
}

export interface BoardFrameEvent {
  frame: string;
  width: number;
  height: number;
  frameTime: string;
}

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function parseError(response: Response): Promise<ApiError> {
  try {
    const body = await response.json();
    return new ApiError(response.status, body.code ?? "error", body.message ?? response.statusText);
  } catch {
    return new ApiError(response.status, "error", response.statusText);
  }
}

export async function fetchSamples(): Promise<SampleInfo[]> {
  const response = await fetch("/api/v1/samples");
  if (!response.ok) {
    throw await parseError(response);
  }
  const body = await response.json();
  return body.samples as SampleInfo[];
}

export async function fetchStatus(): Promise<unknown> {
  const response = await fetch("/api/v1/status");
  if (!response.ok) {
    throw await parseError(response);
  }
  return response.json();
}

export async function inferFile(file: Blob, requestId: string): Promise<InferResult> {
  const form = new FormData();
  form.append("requestId", requestId);
  form.append("target", "pc");
  form.append("file", file, "frame.jpg");
  const response = await fetch("/api/v1/infer", { method: "POST", body: form });
  if (!response.ok) {
    throw await parseError(response);
  }
  return (await response.json()) as InferResult;
}

export async function inferSample(sampleId: string, requestId: string): Promise<InferResult> {
  const form = new FormData();
  form.append("requestId", requestId);
  form.append("target", "pc");
  form.append("sampleId", sampleId);
  const response = await fetch("/api/v1/infer", { method: "POST", body: form });
  if (!response.ok) {
    throw await parseError(response);
  }
  return (await response.json()) as InferResult;
}

export async function listDevices(): Promise<BoardDevice[]> {
  const response = await fetch("/api/v1/k230/ports");
  if (!response.ok) {
    throw await parseError(response);
  }
  const body = await response.json();
  return (body.devices ?? []) as BoardDevice[];
}

export async function connectBoard(port: string, mode: "attach" | "start"): Promise<BoardState> {
  const response = await fetch("/api/v1/k230/connect", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ port, mode }),
  });
  if (!response.ok) {
    throw await parseError(response);
  }
  return (await response.json()) as BoardState;
}

export async function disconnectBoard(): Promise<BoardState> {
  const response = await fetch("/api/v1/k230/disconnect", { method: "POST" });
  if (!response.ok) {
    throw await parseError(response);
  }
  return (await response.json()) as BoardState;
}

/** Creates a request id that is unique inside one browser session. */
export function newRequestId(): string {
  return "r-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
}
