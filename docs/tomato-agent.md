# tomato-agent

Creation and configuration guide for the three-layer assistant of the tomato leaf
identification application. English first, Chinese right below each section.

> Name: **tomato-agent**. The same component ships inside the offline release
> package and can be pulled out of it and deployed on its own, see section 9.

---

## 1. What this is

The assistant of this application is a grounded question-answering pipeline with
three layers. Every layer can answer on its own, so a failure in one layer never
leaves the window mute:

| # | Layer | Where it runs | Needs network |
| --- | --- | --- | --- |
| 1 | Local rules | browser (`AssistantPanel.tsx`) | no |
| 2 | Offline knowledge base | server (`internal/knowledge`) | no |
| 3 | Optional language model | server proxies an OpenAI-compatible endpoint | yes |

Request order: local rules first, then the language model, and the knowledge base
takes over whenever the model is missing, misconfigured or refuses. The answer
always carries its provenance: a source file and a line number.

It is deliberately not a framework: no tool calling, no planner, no memory store.
The value is that every number in an answer can be traced back to a file.

**中文**：本应用的对话智能体是一条"有据可依"的三层问答链路，三层各自都能独立作答，
因此任何一层失效都不会让窗口哑掉：① 浏览器本地规则（离线）；② 服务端离线知识库
（BM25 检索项目资料，输出精确到行号的出处）；③ 可选大模型（服务端代理 OpenAI 兼容端点）。
顺序是：本地规则 → 大模型 → 知识库兜底。它不是通用 Agent 框架，没有工具调用、没有规划器、
没有记忆库，价值在于答案里每个数字都能追回到具体文件与行号。

---

## 2. Files of the component

| File | Role |
| --- | --- |
| `server/internal/api/agent.go` | endpoints, config reading, model call, fallback chain |
| `server/internal/api/server.go` (lines 138-140) | route registration |
| `server/internal/knowledge/knowledge.go` | index loading, BM25 search, per-line focus |
| `server/internal/knowledge/knowledge_test.go` | unit tests for the retrieval |
| `server/cmd/knowledge/main.go` | index builder CLI (read-only on the source tree) |
| `server/internal/api/agent_test.go` | endpoint tests |
| `web/src/components/AssistantPanel.tsx` | panel UI, local rules, source grouping |
| `web/src/lib/agent.ts` | browser client, types |
| `runtime/knowledge/index.json` | the built index |
| `runtime/agent.json` | provider configuration (never committed, never packaged) |
| `runtime/agent.example.json` | configuration template |
| `runtime/agent.openrouter.example.json` | OpenRouter preset, key may stay empty |

**中文**：上表是智能体的全部文件。后端负责检索、模型代理与兜底，前端负责本地规则与出处展示；
`runtime/agent.json` 是唯一存放密钥的文件，既不进版本库也不进发布包。

---

## 3. Architecture

```
browser  AssistantPanel.tsx
   |  ruleAnswer() hit? ---- yes ---> local answer, no network
   |  no
   v
POST /api/v1/agent/ask  { message, history, stage, sample }
   v
server  handleAgentAsk
   |
   +-- cfg.baseUrl and cfg.model present?
   |     +-- yes -> callAgent() -> POST {baseUrl}/chat/completions
   |     |            max_tokens 2048, timeout 90s, stream off
   |     |            ok   -> engine = model name, sources = retrieval hits
   |     |            fail -> fall through to the knowledge layer
   |     +-- no  -> the knowledge layer
   v
knowledge.Search(question, 4)      BM25 over runtime/knowledge/index.json
   |
   +-- Focus(hits, 12) -> sent to the model as cited lines
   +-- Focus(hits, 8)  -> returned verbatim as the offline answer
   |     nothing found -> engine = "none", note = short error
```

**中文**：前端先跑本地规则；未命中则请求后端。后端在配置了 `baseUrl + model` 时调用模型，
失败则回落知识库；知识库也没有命中时返回 `engine="none"` 与一句简短原因。
模型只收到最相关的 12 行要点（带文件名与行号），离线回答取最相关的 8 行原文。

---

## 4. Step-by-step: create and configure

### Step 0 - Prerequisites

- Go toolchain (the project targets Go 1.26), Node.js 20 or newer for the web build.
- For a full release build: the ONNX Runtime package and the runtime assets
  (`build.ps1` expects `-Vendor D:\frontss\vendor\ort-official` and
  `-Package D:\frontss\pkg`, both overridable).
- A project material folder to index (the upstream repository, your notes, session
  logs). The builder never writes into the source tree.

### Step 1 - Build the knowledge index

```powershell
Set-Location D:\frontss\app\server
$env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
go run ./cmd/knowledge -src "D:\K230D-codex" -extra "D:\frontss\app\docs\项目全过程会话记录.md" -out "D:\frontss\app\runtime\knowledge\index.json"
Copy-Item -Force "D:\frontss\app\runtime\knowledge\index.json" "D:\frontss\app\dist\runtime\knowledge\index.json"
```

| Flag | Meaning | Default |
| --- | --- | --- |
| `-src` | folder that is scanned, read only | required |
| `-extra` | comma separated extra files added to the corpus | empty |
| `-out` | file that receives the index | required |
| `-max-bytes` | largest indexed file | 524288 |

Indexed extensions: `.md .txt .py .json .csv .html .log .yml .in .docx` (a `.docx` is
unpacked from `word/document.xml`). The current index holds **356 files / 2819 chunks**
(4,822,373 bytes). The server loads it from `<root>/knowledge/index.json`; if the file
is missing the server still starts, only the knowledge layer is unavailable.

### Step 2 - Write the provider configuration

Copy a template next to the index, in the folder you pass as `-root`:

```powershell
Copy-Item "D:\frontss\app\runtime\agent.example.json" "D:\frontss\app\runtime\agent.json"
Copy-Item "D:\frontss\app\runtime\agent.openrouter.example.json" "D:\frontss\app\runtime\agent.json"
```

```json
{
  "baseUrl": "https://api.moonshot.cn/v1",
  "apiKey": "your key here",
  "model": "kimi-k3",
  "system": ""
}
```

| Field | Required | Notes |
| --- | --- | --- |
| `baseUrl` | yes | up to `/v1`; the server appends `/chat/completions` |
| `apiKey` | no | empty means no `Authorization` header is sent |
| `model` | yes | the model name of the endpoint |
| `system` | no | replaces the built-in system prompt when not empty |

The assistant counts as configured when `baseUrl` **and** `model` are set. The key may
stay empty, which is what the OpenRouter preset is for. For `openrouter.ai` the
server adds the attribution headers `HTTP-Referer` and `X-Title` automatically.

Security rules: the file lives in the runtime folder only, the browser never receives
the key (`GET /api/v1/agent/config` returns only `baseUrl`, `model` and a boolean),
and the packaging step skips `runtime/agent.json` explicitly.

### Step 3 - Build

```powershell
powershell -ExecutionPolicy Bypass -File D:\frontss\app\build.ps1
```

The script installs and builds the frontend, rebuilds the knowledge index, compiles
the Go server for windows/amd64 without cgo, and copies the ONNX Runtime DLLs, the
runtime assets and the index into `dist/`. Useful switches: `-SkipWeb`, `-SkipGo`,
`-SkipKnowledge`, `-KnowledgeSource`, `-Package`, `-Vendor`.

### Step 4 - Start

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File D:\frontss\app\start.ps1
```

or directly:

```powershell
& "D:\frontss\app\dist\tomato-server.exe" -addr 127.0.0.1:8080 -root "D:\frontss\app\dist\runtime" -web "D:\frontss\app\dist\web" -dll "D:\frontss\app\dist\onnxruntime.dll"
```

### Step 5 - Verify

```powershell
Invoke-RestMethod -Uri "http://127.0.0.1:8080/api/v1/agent/config"
```

```json
{
  "configured": true,
  "model": "kimi-k3",
  "baseUrl": "https://api.moonshot.cn/v1",
  "configFile": "D:\frontss\app\dist\runtime\agent.json",
  "knowledge": { "available": true, "files": 356, "chunks": 2819, "source": "D:\K230D-codex" }
}
```

Then ask something:

```powershell
$body = @{ message = "模型怎么压缩后传到板子上"; history = @(); stage = $null; sample = "healthy" } | ConvertTo-Json
Invoke-RestMethod -Uri "http://127.0.0.1:8080/api/v1/agent/ask" -Method Post -ContentType "application/json; charset=utf-8" -Body ([System.Text.Encoding]::UTF8.GetBytes($body))
```

Expected answer shape:

```json
{
  "reply": "...",
  "engine": "kimi-k3",
  "sources": [ { "path": "...", "start": 120, "end": 126, "kind": "md", "score": 7.4 } ],
  "note": ""
}
```

Offline check: empty `baseUrl` in `agent.json`, restart the server, ask again. The
answer now comes from the knowledge layer, `engine` becomes `"knowledge"`, and `note`
states why the model was skipped. That state is the fallback that the offline
package ships with.

### Step 6 - Attach the UI

- Full page: `/assistant` (`web/src/views/AssistantView.tsx`).
- Floating panel: `<AssistantPanel variant="float" />` inside the 3D demo and the
  live view; it starts collapsed and opens as a 311x778 panel.
- The panel sends the current stage and the current sample with every question, so
  the answer can talk about what the user is looking at.

**中文**：创建与配置共六步——① 准备工具链与待索引资料；② 用 `server/cmd/knowledge` 构建索引
（只读扫描源目录，产出 `<root>/knowledge/index.json`，当前 356 文件 / 2819 片段）；
③ 在 `<root>` 下写 `agent.json`（`baseUrl` 与 `model` 必填、`apiKey` 可留空、`system` 可覆盖内置提示词）；
④ `build.ps1` 构建前端、索引与 Go 服务端并汇入 `dist/`；⑤ `start.ps1` 启动，
用 `GET /api/v1/agent/config` 与 `POST /api/v1/agent/ask` 验证；⑥ 用 `/assistant` 整页或
`<AssistantPanel variant="float" />` 悬浮窗接入页面，并把当前阶段与样例随问题一起传上去。

---

## 5. API contract

### GET /api/v1/agent/config

Returns `AgentState`: `configured`, `model`, `baseUrl`, `configFile`, and `knowledge`
with `available`, `files`, `chunks`, `source`, `indexFile`. The key is never included.

### POST /api/v1/agent/ask

Request: `{ "message": string, "history": [{ "role": "user"|"assistant", "text": string }], "stage": number|null, "sample": string }`.
Response: `{ "reply": string, "engine": string, "sources": Source[], "note": string }`.
`engine` is the model name, `"knowledge"`, or `"none"`.

### POST /api/v1/agent/chat

Same request shape, model only. It answers `503 agent_not_configured` when nothing is
configured and `502 agent_failed` when the provider call fails. Prefer `/ask` for the
UI because it already contains the fallback.

### Errors

| Code | Status | Meaning |
| --- | --- | --- |
| `bad_request` | 400 | empty message or broken body |
| `agent_not_configured` | 503 | no `baseUrl` or no `model` (chat only) |
| `agent_failed` | 502 | provider error, message shortened by `shortError` |

**中文**：`/ask` 是 UI 用的统一入口（自带兜底），`/chat` 只走模型。`engine` 三种取值：
模型名、`knowledge`、`none`。`note` 说明回落原因，且供应商返回的原始 payload 会被
`shortError` 截断，不下发到浏览器。

---

## 6. Grounding rules

The system prompt carries the facts of the application, and they are the only
source allowed for numbers:

- preprocessing: short side centred square crop, 224x224, RGB planes, 0-255;
- level 1: health model, two logits, abnormal score p, threshold p >= 0.38;
- level 2: symptoms model, lesion score q, threshold q >= 0.50, otherwise wilt;
- the three recorded samples with their replay values p, q and logits;
- the eight demo stages; the fact that the convolution panel is a teaching kernel
  and the feature maps are schematic, not real activations;
- that the K230D board decides on its own model and the PC does not classify again.

The built-in prompt also states: answer only questions about this demo, never invent
scores, timings, frame rates or occupancy, separate measured values from schematic
ones, say that it does not know when the retrieved material does not contain the
answer, and name the source file when the answer uses a passage.

**中文**：system prompt 里注入应用事实（预处理口径、两级阈值、三个样例的实测值、8 个阶段、
卷积与特征图属原理示意、K230D 板端自行判定），并规定：只答与本演示相关的问题，
不编造分数/耗时/帧率/占用率，区分实测与示意，资料里没有就说不知道，用到片段要注明文件名。

---

## 7. Cost control

| Lever | Value | Why |
| --- | --- | --- |
| cited lines per model call | 12 | a short prompt with precise citations |
| history turns | 6 | older turns rarely change the answer |
| `max_tokens` | 2048 | thinking models need room; 700 produced an empty body |
| request timeout | 90 s | avoids a hanging panel |
| retrieved passages | 4 | enough for coverage, cheap to score |
| streaming | off | simpler, one JSON answer |

**中文**：为了省 token，模型上下文只送最相关的 12 行要点、历史只带最近 6 条、输出上限 2048、
超时 90 秒、检索取前 4 段。早期把 `max_tokens` 设成 700 时思考模型正文被截断为空，因此改为 2048。

---

## 8. Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| `engine="none"`, note says 401 | key missing or wrong | write a valid `apiKey`, restart |
| 404 from the provider | wrong model name | list the models of the endpoint and use one of them |
| empty body, `finish_reason=length` | output budget too small | raise `agentMaxTokens` to 2048 |
| knowledge badge says not built | index missing or not under `<root>/knowledge` | rebuild the index and copy it there |
| answer without sources | question too generic | rephrase with concrete terms from the material |
| panel answers only fixed facts | local rules matched | expected, the local layer never calls the model |

**中文**：上表是最常见的六类问题。注意 `agent.json` 只在服务启动时读取一次，改完必须重启服务。

---

## 9. Offline package and standalone extraction

**The offline release contains this agent as well.** The ZIP that is built from
`dist/` ships the server binary, the ONNX Runtime DLLs, the runtime assets, the
knowledge index (`runtime/knowledge/index.json`) and both configuration templates
(`runtime/agent.example.json`, `runtime/agent.openrouter.example.json`). The only
file that is deliberately left out is `runtime/agent.json`, because it holds the key.

The agent is a component of its own inside that package: it does not need the 3D
demo, the camera or the K230D board. To run it stand-alone, copy this set out of
the package:

```
tomato-server.exe
onnxruntime.dll
onnxruntime_providers_shared.dll
runtime/knowledge/index.json      <- the offline corpus
runtime/agent.json                <- your configuration (create it yourself)
runtime/samples/ + manifest.json  <- the recorded sample facts used in the answers
web/                             <- optional, only for the browser panel
```

Then start it with your own root folder:

```powershell
& ".\tomato-server.exe" -addr 127.0.0.1:8090 -root ".\runtime" -web ".\web" -dll ".\onnxruntime.dll"
```

Notes for the stand-alone case:

- The server refuses to start without the sample assets, so keep `runtime/samples`
  and `runtime/manifest.json`; the ONNX models are only needed for the live
  inference endpoints, not for the assistant.
- Without `agent.json` the assistant runs fully offline on layers 1 and 2: the local
  rules plus the knowledge base over the extracted index.
- With a model configured, only the model call needs the network; the knowledge
  layer is the offline fallback when it fails.
- `runtime/agent.json` must stay out of version control and out of any package.

**中文**：**离线发布包里也包含这个智能体**，而且它是包内可以单独取出的一个组件——
不依赖三维演示、摄像头或 K230D 开发板。单独部署时取出 `tomato-server.exe`、两个 ORT DLL、
`runtime/knowledge/index.json`（离线语料）、自建的 `runtime/agent.json`、
`runtime/samples/` 与 `manifest.json`（答案里用到的样例事实），`web/` 可选（要浏览器面板才需要）。
服务启动时会加载样例资源，缺失会直接启动失败；ONNX 模型只在实时推理接口时才需要。
不带 `agent.json` 时智能体完全离线运行第一层和第二层；离线包里唯一被刻意排除的文件就是
含密钥的 `runtime/agent.json`。

---

## 10. Self check

```powershell
Set-Location D:\frontss\app\server
$env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
go test ./internal/api/... ./internal/knowledge/... -count=1

Set-Location D:\frontss\app\web
npm test
npx tsc --noEmit
```

Checklist:

- [ ] the index reports the expected file and chunk counts in the panel badge
- [ ] `GET /api/v1/agent/config` shows `configured: true` and never a key
- [ ] an answer that uses the material carries `file:line` sources
- [ ] emptying `baseUrl` switches `engine` to `knowledge` and keeps the sources
- [ ] `runtime/agent.json` is not tracked by git and not inside the release ZIP

**中文**：自检命令与验收清单如上。`agent.json` 不入库、不进包是硬性要求，发布脚本会显式跳过它。
