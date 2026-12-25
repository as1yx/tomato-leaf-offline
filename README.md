# Tomato Leaf Health Recognition · Delivery Notes

> English | [简体中文](README.zh-CN.md)

React 19 + TypeScript + Vite frontend; the Go backend runs real inference on the CPU through ONNX Runtime.
The three windows and the API are served from the same origin and listen on `127.0.0.1:8080` by default. Everything runs offline and never reaches the public network.

## 1. Delivery layout

| Path | Contents |
| --- | --- |
| `D:\frontss\app` | Project root (`server\` Go source, `web\` frontend source, `build.ps1`, `start.ps1`, `README.md`) |
| `D:\frontss\app\dist` | **Release directory**: `tomato-server.exe` + `onnxruntime.dll` + `web\` + `runtime\` |
| `D:\frontss\app\dist\web` | Frontend build output only (`index.html` + `assets\`), no backend code |
| `D:\frontss\app\dist\runtime` | Runtime assets: `models\pc\{tomato,symptoms}.onnx`, `samples\`, `reference\`, `manifest.json` |
| `D:\frontss\app\server` | Go server source (`internal\ort`, `internal\vision`, `internal\model`, `internal\board`, `internal\api`) |
| `D:\frontss\app\web` | Frontend source (`src\views`, `src\three`, `src\lib`, `src\components`) |
| `D:\frontss\app\dist-tomato-leaf-offline.zip` | **Offline release package** (26.26 MB): `<pkg>\runtime`, `<pkg>\web`, `tomato-server.exe`, the ONNX Runtime DLL — unzip and run |
| `D:\frontss\app\docs\recordings` | Acceptance evidence: `stage-1..8.png` stage screenshots, `demo-stage1-8.webm` full demo recording |
| `D:\frontss\app\docs\项目全过程会话记录.md` | Full project session log (board deployment, freeze investigation, quantization and pruning), already merged into the knowledge base |
| `D:\frontss\app\runtime\knowledge\index.json` | **Knowledge-base index** (offline search index over the project material), shipped in the release package under `dist\runtime\knowledge\` |
| `D:\frontss\app\build.ps1` | One-command build: install dependencies → build the frontend → cross-compile the exe → copy the DLL and runtime assets |
| `D:\frontss\app\start.ps1` | One-command start: print the three local addresses and launch the service |
| `D:\frontss\pkg` | Original input package (read-only copy after extraction, unmodified) |
| `D:\frontss\vendor` | Official ONNX Runtime 1.32.0 package plus the extracted DLL and C API headers |

## 2. How to start (one command)

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File D:\frontss\app\start.ps1
```

Output:

```
Demo window       http://127.0.0.1:8080/demo
Live recognition  http://127.0.0.1:8080/live
Chat agent        http://127.0.0.1:8080/assistant
```

Add `-OpenBrowser` to open these addresses in the default browser automatically. On a port conflict, change the port with `-Addr 127.0.0.1:8090`.

### 2.1 Runtime dependencies and "why no Docker"

There are only four runtime pieces, all of them inside `dist\` — no database, no message queue, no external service:

| Piece | Size | Notes |
| --- | --- | --- |
| `tomato-server.exe` | 10.31 MB | Statically compiled Go (`CGO_ENABLED=0`, `GOOS=windows`, `GOARCH=amd64`), no libc dependency |
| `onnxruntime.dll` + `onnxruntime_providers_shared.dll` | 19.65 MB | ONNX Runtime 1.32.0; the path is passed with `-dll` and loaded dynamically at runtime |
| 6 static files under `dist\web\` | about 1.2 MB | Frontend build output, served from the same origin by the Go service; Node is used only once, at build time |
| `dist\runtime\` | — | Models, samples, reference tensors, knowledge-base index, `agent.json` |

Deploying to another machine = copy the `dist\` directory + one `start.ps1`; no Node, Python, database or container is needed. The only network dependency is the optional LLM API: when it is not configured, or when a call fails, the service falls back to the local knowledge base automatically.

**This repository ships no Dockerfile. The boundaries are:**

1. `server/internal/ort/ort.go` loads `onnxruntime.dll` dynamically through the Windows loader via `golang.org/x/sys/windows` (so that there is no cgo and no compiler). Building for Linux fails outright: `GOOS=linux go build ./cmd/tomato-server` → `build constraints exclude all Go files in golang.org/x/sys/windows`. A Linux image would first need `ort_linux.go` (build tag + dlopen) and a Linux `libonnxruntime.so`; this repository provides neither.
2. Windows containers could reuse the existing exe with no code changes, but the base image is 5–6 GB and the host needs Windows Pro/Enterprise (Home does not support Windows containers).
3. The board side (CanMV / MicroPython) was never going to run in a container; the on-device flow has nothing to do with Docker.

## 3. The three windows

### /demo — 3D recognition demo (React Three Fiber)

A full-screen 3D scene that plays 8 stages in sequence. **It is not a CSS rotation**:

| Stage | Content |
| --- | --- |
| 1 Original leaf | The real leaf photo floats in 3D with a slight breathing motion |
| 2 Crop | Centered square crop on the short edge → 224×224; the crop frame marks the framing area |
| 3 Channels | Real pixels are read from the model input with Canvas to build three real R/G/B channel textures |
| 4 Unfold | The three channels separate along the Z axis; click one to focus, click empty space to reset |
| 5 Pixels | A local region is magnified into a pixel grid; the numbers are real pixel values |
| 6 Convolution | A 3D teaching kernel slides over the input, showing the 3×3 window, the products, the sum and the output feature map in real time (**labelled: teaching kernel · illustrative**) |
| 7 Features | MobileNetV2 layer features stack up in 3D (**labelled: illustrative feature maps, not real network activations**) |
| 8 Decision | Two-stage cascade decision; bars compare the real scores with the 0.38 / 0.50 threshold lines |

3D interaction:

- Hold and drag = X/Y rotation, wheel = zoom, one-finger drag / two-finger pinch on touch
- Springs back to the default pose after release; "复位视角" (Reset view) snaps back immediately
- Ambient light + directional light with dynamic shadows + a shadow-receiving ground + fog depth
- Click any layer to focus on it alone, click empty space to reset
- Any interaction pauses the demo progression; it resumes after 5 idle seconds or when you press "继续" (Continue)
- Manual next stage (← → or the stage bar at the bottom) and autoplay coexist
- Degrades to a flat static presentation when `prefers-reduced-motion` is set

Keyboard: `1/2/3` switch samples, `←/→` switch stages, `Space` pause/continue, `R` replay.

**Entry page and floating window**: the app home page (`/`) is a two-way entry — "开始实战" (Start live) goes to live recognition and "观看示例" (Watch demo) goes to the 3D demo; the choice is stored in sessionStorage so a refresh keeps it, and browser Back returns to the home page so you can choose again. Both pages carry the chat agent on the left, **collapsed by default** into a small pill (160×52); it expands into the full chat window only when you click "展开" (Expand); the layout after entering a page is unchanged (AI on the left).

**Floating chat window on the left**: the chat agent lives on the same page as the 3D scene, floating on the empty left side as a collapsible window. It knows the current stage and the current sample, so you can ask directly "what is this stage doing", and you can also ask about the history and conclusions in the project material. Clicking "收起 / 展开" (Collapse / Expand) on the right of the title folds it into a small pill that does not cover the scene; when the window is ≤ 900px wide it automatically becomes a bottom panel. Closing the floating window does not affect the 3D interaction (drag, wheel and click-to-focus all keep working).

### /live — Live recognition

External camera (permission, single shot, continuous), local images and samples (real ONNX execution), K230D board (frames and scores streamed over SSE), performance line chart for the last 5 seconds. Unchanged from before.

### /assistant — Chat agent window

Three answering layers, each a fallback for the one before, so the window never goes silent:

1. **Local rules**: fixed questions about "sample scores / thresholds / model structure / preprocessing / convolution illustration / current stage" are answered directly, without network access.
2. **Knowledge-base retrieval (new in this round)**: everything else goes through offline retrieval — the server runs BM25 over the index to find the most relevant fragments and returns the original sources together with the answer. The index is built from the project material itself: the `D:\K230D-codex` repository (board code, deployment packages, experiment reports, thesis and defense material) plus the full project session log. Currently **356 files / 2819 fragments**, fully offline.
3. **Optional LLM**: once `agent.json` is configured, the server proxies an OpenAI-compatible endpoint and injects the retrieved fragments together with the sample's real scores, the cascade thresholds and the current stage into the system prompt, so the model answers **on the basis of evidence**.

- Two badges sit in the top-right corner of the UI: the engine badge (local rules / model connected) and the knowledge-base badge (file count · fragment count); the matched sources (`file:start-end`) are listed under each answer.
- Without a configured model, a knowledge-base answer returns **the key points extracted from the original text for that question** (every line carries `file:line`, and no conclusion is invented); the extraction scores the lines of the matched fragments by the weight of the question terms, takes the 8 most relevant lines and orders them by document order. With a model configured, the same fragments produce a written answer.
- The key lives only on the server; the browser always talks to the local `/api/v1/...` endpoints.

You can ask: the scores and decisions of the three samples, the model structure and cascade thresholds, the preprocessing convention, the convolution illustration, what each stage does, and project-history questions such as "why did the board freeze", "how was the model compressed and put on the board" or "what is the non-healthy recall".

The same panel is also available as a full page at `/assistant`, with identical code and capabilities; the floating window in the 3D demo page is its floating form.

Creation and configuration steps are in [`docs/tomato-agent.md`](docs/tomato-agent.md): English first with Chinese alongside, covering index building, configuration format, API contract, cost control, troubleshooting, and **how to deploy this agent alone out of the offline release package**.
`?stage=n` selects the current stage (`/assistant?stage=4`).

#### API configuration

Copy `agent.example.json` to `agent.json` and fill in the key; the path depends on the `-root` given at startup:

| How the service is started | Config file path |
| --- | --- |
| In-project `start.ps1` (root = `D:\frontss\app\runtime`) | `D:\frontss\app\runtime\agent.json` |
| Release package (`tomato-server.exe -root <pkg>\runtime`) | `<pkg>\runtime\agent.json` |
| Custom `-root` | `<your root>\agent.json` |

Format (`agent.example.json` in the same directory is the template):

```json
{
  "baseUrl": "https://your-endpoint/v1",
  "apiKey": "write your API key here",
  "model": "your model name",
  "system": ""
}
```

* `baseUrl` goes up to `/v1`; the server appends `/chat/completions` itself and uses Bearer authentication.
* Leave `system` empty to use the built-in system prompt (answer only about this demo, take scores only from facts, distinguish measured from illustrative, be concise in Chinese, and never invent numbers when unsure).
* It is read once at startup; restart the service after a change. `GET /api/v1/agent/config` only echoes baseUrl/model and "whether configured", and **never returns the key**.
* The release package contains only `agent.example.json`, never a real key; `agent.json` is created by the user and must not be committed or packaged. The packaging script explicitly skips `runtime\agent.json`.
* Verified working: Moonshot `https://api.moonshot.cn/v1` + `kimi-k3` (models available under the account: `kimi-k3`, `kimi-k3.1-pro`). Reasoning models need enough output budget, so set `agentMaxTokens` to 2048; only the 12 most relevant lines are sent as context and only the last 6 history entries are kept, to bound the cost of a single question.

#### OpenRouter preset (`apiKey` may be left empty)

`runtime/agent.openrouter.example.json` is a ready template; copy it to `agent.json`:

```json
{
  "baseUrl": "https://openrouter.ai/api/v1",
  "apiKey": "",
  "model": "openrouter/auto",
  "system": ""
}
```

* **`apiKey` may be empty**: with an empty key the server **sends no `Authorization` header** but **still makes the call**; if the endpoint allows keyless access it works as is, and you can fill the key in when one is required (OpenRouter free models are usually written as `xxx:free`).
* Measured on a temporary instance (without changing the current configuration): OpenRouter + empty key → the call returned 401 → automatic fallback to knowledge-base extraction, and the answer carried "语言模型不可用：语言模型返回 401" (LLM unavailable: the LLM returned 401).
* With OpenRouter the `HTTP-Referer` and `X-Title` attribution headers are added automatically; other providers do not get them.
* "Whether configured" now depends only on `baseUrl` + `model`, no longer on the key; a failed call still falls back to knowledge-base extraction.

## 4. Commands that were run

```powershell
# Go server (the local Go is windows/386, so amd64 must be cross-compiled; no gcc, hence no cgo)
$env:GOARCH="amd64"; $env:CGO_ENABLED="0"
Set-Location D:\frontss\app\server
go build ./...
go vet -unsafeptr=false ./...
$env:TOMATO_ROOT="D:\frontss\app\runtime"; $env:TOMATO_ORT_DLL="D:\frontss\app\runtime\onnxruntime.dll"
go test ./internal/... -count=1

# Knowledge-base index (read-only scan of D:\K230D-codex, written to runtime\knowledge\index.json)
Set-Location D:\frontss\app\server
go run ./cmd/knowledge -src D:\K230D-codex -extra D:\frontss\app\docs\项目全过程会话记录.md -out D:\frontss\app\runtime\knowledge\index.json
go test ./internal/knowledge/... -count=1

# Frontend (three + @react-three/fiber added, everything bundled locally, no CDN)
Set-Location D:\frontss\app\web
npm install --no-audit --no-fund three @react-three/fiber @types/three
npm test            # 4 passed
npm run build       # tsc --noEmit && vite build

# One-command build of the release directory
powershell -NoProfile -ExecutionPolicy Bypass -File D:\frontss\app\build.ps1

# Start
powershell -NoProfile -ExecutionPolicy Bypass -File D:\frontss\app\start.ps1
```

Frontend build output (offline):

| File | Size | gzip |
| --- | --- | --- |
| `assets\index-*.js` (app core) | 232.38 kB | 72.81 kB |
| `assets\r3f-*.js` | 189.26 kB | 59.57 kB |
| `assets\three-*.js` | 764.00 kB | 192.53 kB |
| `assets\DemoView-*.js` | 22.88 kB | 7.64 kB |
| `assets\index-*.css` | 10.67 kB | 2.93 kB |

Three.js and R3F are split into separate chunks and **loaded on demand**: `/live` and `/assistant` do not load the 3D code.

## 5. Measured scores of the three samples (real ONNX Runtime, decoded by Go)

From `POST /api/v1/infer` (multipart upload of the original image; the server decodes → crops → resizes → runs both ONNX stages):

| Sample | Stage-1 anomaly score p | Stage-2 lesion score q | Decision | Time | Input tensor SHA-256 |
| --- | --- | --- | --- | --- | --- |
| healthy.jpg | 0.022280126348364137 | not triggered (p < 0.38) | healthy | 6.8 ms | `e456e4274a74…` |
| wilt.png | 0.9307447204003491 | 0.039529671861136075 | wilt | 15.4 ms | `e31aad70d628…` |
| lesion.jpg | 0.9979162485254212 | 0.9889671694610965 | lesion | 11.8 ms | `0161ba8b4518…` |

Thresholds: stage 1 decides "anomaly" at p ≥ 0.38; stage 2 decides "lesion" at q ≥ 0.50, otherwise "wilt". All three images go through the real models; there are no simulated scores. Stage 8 of the 3D demo shows this same set of real scores.

## 6. Differences from the reference implementation

| Item | healthy.jpg | wilt.png | lesion.jpg |
| --- | --- | --- | --- |
| Input tensor byte-identical to the reference | no | **yes (identical)** | no |
| Tensor maxAbsDiff (0–255 scale) | 11 | 0 | 18 |
| Tensor meanAbsDiff | 0.49789 | 0.00000 | 0.56721 |
| Stage-1 score minus reference | 6.7e-4 | 0 | 1.5e-4 |
| Stage-2 score minus reference | — | 0 | 5.9e-6 |
| Label matches | matches | matches | matches |

* Source of the differences: the Go standard-library JPEG decoder differs from libjpeg in dequantization/IDCT and chroma upsampling; it is not a model or threshold difference.
* **Alignment metrics of ≤ 1e-5 are achieved on the basis of "the same original tensor"**: feeding the reference tensor directly makes both stages' logits identical to the reference `verified.jsonl` (healthy p=0.0216113398, wilt p=0.9307447204 q=0.03952967, lesion p=0.9977703419 q=0.98897302).
* Crop convention: centered square crop on the short edge + linear resize to 224×224; **it is not exact leaf segmentation**, and the UI says so.
* Convolution and feature maps: all of them are **illustrative / illustrative feature maps**; both the UI and this document label them explicitly and they never pose as real network activations.

## 7. Three real defects fixed before delivery

1. **Out-of-bounds read while resizing**: when **upsampling** (source image smaller than 224×224), the second interpolation tap in `internal/vision/resize.go` read past the end of the image and triggered a panic; the boundary rule now matches OpenCV.
2. **Values lost when the binding layer moves the stack**: `internal/ort/ort.go` handed the address of a **stack variable** to ONNX Runtime for write-back, so when the goroutine stack grew and moved, the write landed on the old stack and the runtime returned an empty tensor. About 30% of requests returned 503 under HTTP load testing. All buffers handed to C are now heap-allocated, and `runtime.KeepAlive` keeps the input buffer alive until after Run.
3. **Disconnected-state events were dropped**: when the event queue was full, new states were discarded; it now drops the oldest event instead, so the latest state always arrives.

## 8. Browser testing and acceptance results (completed this round)

| Acceptance item | Method | Result |
| --- | --- | --- |
| 3D drag rotation | Real pointer drag in the in-app browser, canvas pixel hash compared | passed (the picture really changes) |
| Wheel zoom | Wheel events + pixel hash comparison | passed |
| Click a layer to focus | Click + pixel hash comparison | passed |
| Auto-pause after interaction | Progress bar stopped at 33% after interaction | passed (auto-advance really is frozen) |
| The 8 stage pictures | Screenshot of every stage kept | `docs\recordings\stage-1.png` … `stage-8.png` |
| Full stage 1–8 demo | In-page MediaRecorder recording (including drag and wheel interaction) | `docs\recordings\demo-stage1-8.webm` (27.66 MB, WebM/Matroska, plays natively in Chrome/Edge) |
| Browser console | Collected during the whole recording | no errors |
| 60 real HTTP inferences under load | `POST /api/v1/infer` 60 times in a row | **ok=60 / fail=0** (the same measurement before the fix was ok=42 / fail=18) |

Recording output directory: `D:\frontss\app\docs\recordings\`.

* The video is **WebM** (no ffmpeg / OBS on this machine, and no external tool was installed); if you need MP4, remux it on a machine that has ffmpeg.
* The video records the canvas content (the 3D scene + the 3D caption boards); it does not include HTML overlays such as the DOM sidebar or the stage bar.
* The capture service used for the recording is in `scripts\recorder\`; it exists only for acceptance evidence and is not part of the product release.

## 9. Items that still need on-device verification

The following still need a human / a real device:

1. **3D interaction feel**: the sensitivity of drag / wheel / touch pinch, the rhythm of the spring-back, the hit range of click-to-focus — the functions are objectively verified to work, but the feel should still be confirmed by a person.
2. **Stage pictures**: composition, occlusion and legibility of the 8 stages at 1080p — screenshots of every stage were kept this round, but they should still be confirmed on a real large screen.
3. **Performance**: the target is smooth running on an ordinary 1080p PC; the pixel grid and convolution output are carried by an InstancedMesh (≤ 256 instances per stage), but the frame rate was not measured.
4. **External camera**: permission, continuous recognition frame rate, single shot / stop — not tested with a real camera.
5. **K230D board**: the serial protocol layer has unit tests against an in-memory simulated serial port, but there was **no real-board integration**: frame streaming, result frame rate and serial release are all unverified.
6. **Two windows open for 10 minutes**: no long-run stability test.
7. **Real KPU utilisation**: the board only reports the timestamps it measured itself; the UI neither shows nor guesses anything beyond that.
8. The board firmware version was not verified (`versionVerified=false` in `/api/v1/status`); this handover **writes no files to the board, does not modify the factory main.py, does not flash firmware and does not interrupt the factory program**; the board connection is a read-only attach by default.

## 10. API quick reference

```
GET  /demo                          3D demo window
GET  /live                          Live recognition window
GET  /assistant                     Chat agent window (?stage=n selects the stage)
GET  /api/v1/samples                Sample list (labelled as "sample replay")
GET  /api/v1/samples/{id}/image     Original sample image
GET  /api/v1/samples/{id}/crop.png  Crop generated from the model input tensor
GET  /api/v1/status                 Runtime, model hashes, serial status
GET  /api/v1/config                 Thresholds and labels
POST /api/v1/infer                  multipart: file / sampleId, requestId, target
GET  /api/v1/k230/ports             Serial candidates (VID 0x1209 / PID 0xABD1)
POST /api/v1/k230/connect           Connect to the board (attach is read-only / start sends the bundled fixed script only when 0x87 reports idle)
POST /api/v1/k230/disconnect        Disconnect and release the serial port
GET  /api/v1/k230/stream            SSE: status / frame / result
GET  /api/v1/agent/config            Agent configuration status (configured / baseUrl / model / config file path, no key)
POST /api/v1/agent/chat              Agent chat {message, history, stage, sample} (LLM only)
POST /api/v1/agent/ask               Unified agent entry: retrieve from the knowledge base first, then call the LLM when needed; returns {reply, engine, sources[]}
```

Error conventions: bad image 400, over the 10 MiB limit 413, `target=k230` 409, cross-origin Origin 403, unknown sample 404, model unavailable 503.
The API only accepts same-origin requests; it accepts no arbitrary file path and no serial command submitted by the frontend.
