# 番茄叶片健康识别 · 交付说明

> [English](README.md) | 简体中文

React 19 + TypeScript + Vite 前端，Go 后端通过 ONNX Runtime 在 CPU 上做真实推理。
三个窗口与 API 同源提供，默认监听 `127.0.0.1:8080`，全程离线，不访问任何外网。

## 1. 交付路径

| 路径 | 内容 |
| --- | --- |
| `D:\frontss\app` | 工程根目录（`server\` Go 源码、`web\` 前端源码、`build.ps1`、`start.ps1`、`README.md`） |
| `D:\frontss\app\dist` | **发布目录**：`tomato-server.exe` + `onnxruntime.dll` + `web\` + `runtime\` |
| `D:\frontss\app\dist\web` | 仅前端构建产物（`index.html` + `assets\`），不含任何后端代码 |
| `D:\frontss\app\dist\runtime` | 运行资源：`models\pc\{tomato,symptoms}.onnx`、`samples\`、`reference\`、`manifest.json` |
| `D:\frontss\app\server` | Go 服务端源码（`internal\ort`、`internal\vision`、`internal\model`、`internal\board`、`internal\api`） |
| `D:\frontss\app\web` | 前端源码（`src\views`、`src\three`、`src\lib`、`src\components`） |
| `D:\frontss\app\dist-tomato-leaf-offline.zip` | **离线发布包**（27.33 MB）：`<包>\runtime`、`<包>\web`、`tomato-server.exe`、ONNX Runtime DLL，解压即用 |
| `D:\frontss\app\docs\recordings` | 验收取证：`stage-1..8.png` 阶段截图、`demo-stage1-8.webm` 完整演示录屏 |
| `D:\frontss\app\docs\项目全过程会话记录.md` | 项目全过程会话记录（板端部署、卡死排查、量化与剪枝方案），已并入知识库 |
| `D:\frontss\app\runtime\knowledge\index.json` | **知识库索引**（项目资料的离线检索索引），随发布包分发到 `dist\runtime\knowledge\` |
| `D:\frontss\app\build.ps1` | 一键构建：装依赖 → 前端构建 → 交叉编译 exe → 复制 DLL 与运行资源 |
| `D:\frontss\app\start.ps1` | 一键启动：打印三个本地地址并拉起服务 |
| `D:\frontss\pkg` | 原始输入包（解压后的只读副本，未改动） |
| `D:\frontss\vendor` | ONNX Runtime 1.32.0 官方包及其解出的 DLL 与 C API 头文件 |

## 2. 启动方法（一条命令）

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File D:\frontss\app\start.ps1
```

输出：

```
演示窗口    http://127.0.0.1:8080/demo
实时识别    http://127.0.0.1:8080/live
对话智能体  http://127.0.0.1:8080/assistant
```

加 `-OpenBrowser` 会自动用默认浏览器打开这些地址。端口冲突时用 `-Addr 127.0.0.1:8090` 换端口。

### 2.1 运行时依赖与「为什么不用 Docker」

运行时只有四样东西，全部在 `dist\` 里，没有数据库、消息队列或外部服务：

| 组成 | 大小 | 说明 |
| --- | --- | --- |
| `tomato-server.exe` | 10.31 MB | Go 静态编译（`CGO_ENABLED=0`、`GOOS=windows`、`GOARCH=amd64`），不依赖 libc |
| `onnxruntime.dll` + `onnxruntime_providers_shared.dll` | 19.65 MB | ONNX Runtime 1.32.0，由 `-dll` 参数指定路径、运行时动态加载 |
| `dist\web\` 6 个静态文件 | 约 1.2 MB | 前端构建产物，由 Go 服务同源托管；Node 只在构建时用一次 |
| `dist\runtime\` | — | 模型、样例、参考张量、知识库索引、`agent.json` |

换机器部署 = 拷 `dist\` 目录 + 一条 `start.ps1`，不需要装 Node、Python、数据库或容器。唯一的网络依赖是可选的大模型 API：未配置或调用失败时自动回落本地知识库。

**本仓库不提供 Dockerfile，边界如下：**

1. `server/internal/ort/ort.go` 通过 `golang.org/x/sys/windows` 用 Windows 加载器动态载入 `onnxruntime.dll`（为的是无 cgo、无编译器）。实测 `GOOS=linux go build ./cmd/tomato-server` 直接失败：`build constraints exclude all Go files in golang.org/x/sys/windows`。要做 Linux 镜像，需先加 `ort_linux.go`（build tag + dlopen）并配 Linux 版 `libonnxruntime.so`，本仓库未提供。
2. Windows 容器可以零改代码复用现有 exe，但基础镜像 5–6 GB，且宿主机需 Windows 专业版/企业版（家庭版不支持 Windows 容器）。
3. 板端（CanMV / MicroPython）本来也不在容器里，端侧流程与 Docker 无关。

## 3. 三个窗口

### /demo —— 三维识别演示（React Three Fiber）

全屏三维场景，8 个阶段连贯播放，**不是 CSS 旋转**：

| 阶段 | 内容 |
| --- | --- |
| 1 原叶 | 真实叶片照片三维悬浮，轻微呼吸浮动 |
| 2 裁剪 | 短边居中正方形裁剪 → 224×224，裁剪框标出取景范围 |
| 3 通道 | 从模型输入用 Canvas 读取真实像素，生成 R/G/B 三个真实通道纹理 |
| 4 展开 | 三个通道沿 Z 轴立体分开，可点选聚焦、点空白复位 |
| 5 像素 | 局部区域放大成像素网格，数值是真实像素 |
| 6 卷积 | 三维教学核沿输入滑动，实时显示 3×3 区域、乘积、求和与输出特征图（**标注：教学卷积核·原理示意**） |
| 7 特征 | MobileNetV2 逐层特征立体堆叠（**标注：示意特征图，非真实网络激活**） |
| 8 判定 | 一级/二级级联判断，柱状对比真实分数与 0.38 / 0.50 阈值线 |

三维交互：

- 鼠标按住拖动 = X/Y 旋转，滚轮 = 缩放，触摸单指拖动 / 双指捏合缩放
- 松手后弹簧回正；「复位视角」立即回正
- 环境光 + 平行光动态阴影 + 接收阴影的地面 + 雾化景深
- 点击任一图层独立聚焦查看，再点空白复位
- 任一交互自动暂停演示推进，5 秒无操作或手动「继续」后恢复
- 手动下一阶段（← → 或底部阶段条）与自动播放并存
- `prefers-reduced-motion` 时退化为平面静态展示

键盘：`1/2/3` 切样例、`←/→` 切阶段、`空格` 暂停/继续、`R` 重播。

**入口与悬浮窗**：应用首页（`/`）是二选一入口——「开始实战」进实时识别、「观看示例」进三维演示；
选择记在 sessionStorage，刷新不会丢；浏览器后退回到首页可重新选择。两个页面左侧都悬浮着对话智能体，
**默认收起**成一个小药丸（160×52），点「展开」才展开成完整对话窗；进入页面后的布局与此前一致（AI 在左侧）。

**左侧悬浮对话窗**：对话智能体与三维场景在同一页面，左侧空白处悬浮一个可收起的聊天窗，
它知道当前阶段与当前样例，可以直接问"现在这个阶段在做什么"，也可以问项目资料里的历史与结论。
点击标题右侧的「收起 / 展开」可折叠成小药丸，不遮挡场景；窗口宽度 ≤ 900px 时自动变为底部面板。
关掉悬浮窗也不影响三维交互（拖动、滚轮、点击聚焦均照常）。

### /live —— 实时识别

外接摄像头（授权、单拍、连续）、本地图片与样例（真实执行 ONNX）、K230D 开发板（SSE 回传画面与分数）、近 5 秒性能折线。与之前一致。

### /assistant —— 对话智能体窗口

三层作答，逐层兜底，任何一层失效都不会让窗口哑掉：

1. **本地规则**：命中"样例分数 / 阈值 / 模型结构 / 预处理 / 卷积示意 / 当前阶段"这类固定口径时直接给结论，不联网。
2. **知识库检索（本轮新增）**：其余问题走离线检索——服务端用 BM25 在索引里找最相关的若干片段，把原文出处一并返回。索引来源是项目资料本身：`D:\K230D-codex` 仓库（板端代码、部署包、实验报告、论文与答辩材料）+ 项目全过程会话记录。当前 **356 个文件 / 2819 个片段**，完全离线，不联网。
3. **可选大模型**：配置了 `agent.json` 后，服务端代理 OpenAI 兼容端点，并把检索到的片段连同样例真实分数、级联阈值、当前阶段注入 system prompt，让模型在**有据可依**的前提下作答。

- 界面右上角有两个徽标：引擎徽标（本地规则 / 已接入模型）与知识库徽标（文件数 · 片段数），答案下方列出命中来源（`文件:起-止`）。
- 未配置模型时，知识库回答给出的是**按问题抽取的原文要点**（每条都带 `文件:行号`，不会编造结论）；
  抽取方式是在命中的片段里按问题词权重逐行打分，取最相关的 8 行并按文档顺序排列。
  配置模型后则是基于同一批片段的成文回答。
- 密钥只落在服务端，浏览器始终只与本地 `/api/v1/...` 通信。

可问：三个样例的分数与判定、模型结构与级联阈值、预处理口径、卷积示意、各阶段在做什么，以及"板端为什么会卡死""模型怎么压缩后传到板子上""非健康召回率是多少"这类项目历史与结论问题。

同一个面板也以整页形式提供在 `/assistant`，两边代码与能力一致；三维演示页里的悬浮窗是它的浮动形态。

创建与配置步骤见 [`docs/tomato-agent.md`](docs/tomato-agent.md)：英文优先、中英对照，含索引构建、配置写法、接口契约、
成本控制、排错，以及**从离线发布包中单独取出该智能体**部署的方法。
支持 `?stage=n` 定位当前阶段（`/assistant?stage=4`）。

#### API 写在这里

把 `agent.example.json` 复制成 `agent.json` 并填入密钥即可，路径取决于服务启动时给的 `-root`：

| 启动方式 | 配置文件路径 |
| --- | --- |
| 工程内 `start.ps1`（root = `D:\frontss\app\runtime`） | `D:\frontss\app\runtime\agent.json` |
| 发布包（`tomato-server.exe -root <包>\runtime`） | `<包>\runtime\agent.json` |
| 自定义 `-root` | `<你指定的 root>\agent.json` |

格式（同目录 `agent.example.json` 已给出模板）：

```json
{
  "baseUrl": "https://你的服务地址/v1",
  "apiKey": "在这里写入你的 API Key",
  "model": "你的模型名称",
  "system": ""
}
```

* `baseUrl` 填到 `/v1` 为止，服务端自行拼接 `/chat/completions`；用 Bearer 认证。
* `system` 留空则使用内置 system prompt（只答本演示、分数只来自事实、区分实测与示意、中文简洁、不确定不编数字）。
* 服务启动时读取一次，改完重启服务生效；`GET /api/v1/agent/config` 只回显 baseUrl/model 与"是否已配置"，**不下发密钥**。
* 发布包内只包含 `agent.example.json`，不含任何真实密钥；`agent.json` 由使用者自行创建，请不要提交到代码仓库或打进发布包。
  打包脚本会显式跳过 `runtime\agent.json`。
* 已验证可用的模型：Moonshot `https://api.moonshot.cn/v1` + `kimi-k3`（账户下可用模型为 `kimi-k3`、`kimi-k3.1-pro`）。
  思考模型需要留足输出额度，`agentMaxTokens` 设为 2048；上下文只送最相关的 12 行要点，历史只带最近 6 条，以控制单次问答的消耗。

#### OpenRouter 预设（apiKey 可以留空）

`runtime/agent.openrouter.example.json` 是现成模板，复制成 `agent.json` 即可：

```json
{
  "baseUrl": "https://openrouter.ai/api/v1",
  "apiKey": "",
  "model": "openrouter/auto",
  "system": ""
}
```

* **`apiKey` 允许留空**：留空时服务端**不发 `Authorization` 头**、但**仍会发起调用**，接口若支持免 key 访问就直接可用；
  需要 key 时填上即可（OpenRouter 的免费模型通常写成 `xxx:free`）。
* 已用临时实例实测（不改当前配置）：OpenRouter + 空 key → 调用返回 401 → 自动回落知识库要点抽取，回答附"语言模型不可用：语言模型返回 401"。
* 走 OpenRouter 时会自动带上 `HTTP-Referer` 与 `X-Title` 两个归因头，其它供应商不会带。
* "是否已配置"只看 `baseUrl` + `model`，不再要求 key；调用失败仍然自动回落到知识库要点抽取。

## 4. 已执行的命令

```powershell
# Go 服务端（本机 Go 为 windows/386，必须交叉编译 amd64；无 gcc，因此不用 cgo）
$env:GOARCH="amd64"; $env:CGO_ENABLED="0"
Set-Location D:\frontss\app\server
go build ./...
go vet -unsafeptr=false ./...
$env:TOMATO_ROOT="D:\frontss\app\runtime"; $env:TOMATO_ORT_DLL="D:\frontss\app\runtime\onnxruntime.dll"
go test ./internal/... -count=1

# 知识库索引（只读扫描 D:\K230D-codex，输出到 runtime\knowledge\index.json）
Set-Location D:\frontss\app\server
go run ./cmd/knowledge -src D:\K230D-codex -extra D:\frontss\app\docs\项目全过程会话记录.md -out D:\frontss\app\runtime\knowledge\index.json
go test ./internal/knowledge/... -count=1

# 前端（新增 three + @react-three/fiber，全部本地打包，无 CDN）
Set-Location D:\frontss\app\web
npm install --no-audit --no-fund three @react-three/fiber @types/three
npm test            # 4 项通过
npm run build       # tsc --noEmit && vite build

# 一键构建发布目录
powershell -NoProfile -ExecutionPolicy Bypass -File D:\frontss\app\build.ps1

# 启动
powershell -NoProfile -ExecutionPolicy Bypass -File D:\frontss\app\start.ps1
```

前端构建产物（离线）：

| 文件 | 大小 | gzip |
| --- | --- | --- |
| `assets\index-*.js`（应用主体） | 232.38 kB | 72.81 kB |
| `assets\r3f-*.js` | 189.26 kB | 59.57 kB |
| `assets\three-*.js` | 764.00 kB | 192.53 kB |
| `assets\DemoView-*.js` | 22.88 kB | 7.64 kB |
| `assets\index-*.css` | 10.67 kB | 2.93 kB |

Three.js 与 R3F 单独分包并**按需加载**：`/live` 与 `/assistant` 不加载三维代码。

## 5. 三张样例的实测分数（真实 ONNX Runtime，Go 自解码）

来自 `POST /api/v1/infer`（multipart 上传原图，服务端解码 → 裁剪 → 缩放 → 两级 ONNX 推理）：

| 样例 | 一级异常分数 p | 二级病变分数 q | 判定 | 耗时 | 输入张量 SHA-256 |
| --- | --- | --- | --- | --- | --- |
| healthy.jpg | 0.022280126348364137 | 未触发（p < 0.38） | 健康 | 6.8 ms | `e456e4274a74…` |
| wilt.png | 0.9307447204003491 | 0.039529671861136075 | 枯萎 | 15.4 ms | `e31aad70d628…` |
| lesion.jpg | 0.9979162485254212 | 0.9889671694610965 | 病变 | 11.8 ms | `0161ba8b4518…` |

阈值：一级 p ≥ 0.38 判异常，二级 q ≥ 0.50 判病变，否则判枯萎。三张图全部走真实模型，没有任何仿真分数。
三维演示的第 8 阶段展示的也是这组真实分数。

## 6. 与参考实现的差异

| 项目 | healthy.jpg | wilt.png | lesion.jpg |
| --- | --- | --- | --- |
| 输入张量是否与参考字节一致 | 否 | **是（完全一致）** | 否 |
| 张量 maxAbsDiff（0–255 标度） | 11 | 0 | 18 |
| 张量 meanAbsDiff | 0.49789 | 0.00000 | 0.56721 |
| 一级分数与参考之差 | 6.7e-4 | 0 | 1.5e-4 |
| 二级分数与参考之差 | — | 0 | 5.9e-6 |
| 标签是否一致 | 一致 | 一致 | 一致 |

* 差异来源：Go 标准库 JPEG 解码器与 libjpeg 的反量化/IDCT 与色度上采样不同；不是模型或阈值差异。
* **≤ 1e-5 的对齐指标以"同一份原始张量"为口径达成**：直接喂入参考张量时两级 logits 与参考 `verified.jsonl` 完全相同
  （healthy p=0.0216113398、wilt p=0.9307447204 q=0.03952967、lesion p=0.9977703419 q=0.98897302）。
* 裁剪口径：短边居中正方形裁剪 + 线性缩放到 224×224，**不是精确叶片分割**；界面里也这样标注。
* 卷积与特征图：均为**原理示意 / 示意特征图**，界面与本文档都明确标注，不冒充真实网络激活。

## 7. 交付前修复的三个真实缺陷

1. **缩放越界读**：`internal/vision/resize.go` 在**上采样**时（源图小于 224×224）第二个插值抽头会读到图像末尾之外，触发 panic；边界规则已改为与 OpenCV 一致。
2. **绑定层栈搬迁丢值**：`internal/ort/ort.go` 把**栈上变量**的地址交给 ONNX Runtime 写回，goroutine 栈增长搬迁时写入落到旧栈，运行时返回空张量。HTTP 压测中约 30% 的请求返回 503。现已把所有交给 C 的缓冲区改为堆分配，并用 `runtime.KeepAlive` 保证输入缓冲存活到 Run 之后。
3. **断开状态事件被丢弃**：事件队列满时新状态会被丢掉，改为丢弃最旧事件、保证最新状态送达。

## 8. 浏览器实测与验收结果（本轮已完成）

| 验收项 | 方式 | 结果 |
| --- | --- | --- |
| 三维拖动旋转 | 内置浏览器真实指针拖动，比对 canvas 像素哈希 | 通过（画面确实改变） |
| 滚轮缩放 | 滚轮事件 + 像素哈希比对 | 通过 |
| 点击图层聚焦 | 点击 + 像素哈希比对 | 通过 |
| 交互后自动暂停 | 交互后进度条停在 33% | 通过（自动推进确实被冻结） |
| 8 个阶段画面 | 逐阶段截图留存 | `docs\recordings\stage-1.png` … `stage-8.png` |
| 阶段 1—8 完整演示 | 页面内 MediaRecorder 录屏（含拖动与滚轮交互） | `docs\recordings\demo-stage1-8.webm`（27.66 MB，WebM/Matroska，Chrome/Edge 原生可播） |
| 浏览器控制台 | 整场录制期间采集 | 无 error |
| HTTP 60 次真实推理压测 | `POST /api/v1/infer` 连续 60 次 | **ok=60 / fail=0**（修复前同口径为 ok=42 / fail=18） |

录制产物目录：`D:\frontss\app\docs\recordings\`。

* 视频为 **WebM**（本机无 ffmpeg / OBS，未安装任何外部工具）；需要 MP4 时可在装有 ffmpeg 的机器上转封装。
* 视频记录的是 canvas 内容（三维场景 + 三维字幕牌），不含 DOM 侧栏、阶段条等 HTML 覆盖层。
* 录屏用的采集服务在 `scripts\recorder\`，只用于验收取证，不属于产品发布内容。

## 9. 仍需实机验证的项

以下仍需真人 / 真机核对：

1. **三维交互手感**：拖动/滚轮/触摸捏合的灵敏度、弹性回正的节奏、点击聚焦的命中范围——功能已客观验证有效，手感仍建议真人上手确认。
2. **各阶段画面**：8 个阶段在 1080P 下的构图、遮挡与可读性——本轮已逐阶段截图留存，仍建议在真机大屏上再确认。
3. **性能**：目标为普通 1080P 电脑流畅运行；像素网格与卷积输出已用 InstancedMesh 承载（每阶段实例数 ≤ 256），但帧率未实测。
4. **外接摄像头**：授权、连续识别帧率、单拍/停止，无摄像头实测。
5. **K230D 开发板**：串口协议层已用内存模拟串口做单测，但**没有真板联调**：画面回传、结果帧率、串口释放均未验证。
6. **双窗口同开 10 分钟**：稳定性未做长跑。
7. **KPU 真实占用率**：板端只回传它自己测的时间戳，界面不显示也不推测。
8. 板端固件版本未核验（`/api/v1/status` 里 `versionVerified=false`），本交接**不向开发板写入任何文件、不改原厂 main.py、不刷固件、不打断原厂程序**；板端连接默认是只读 attach。

## 10. 接口速查

```
GET  /demo                          三维演示窗口
GET  /live                          实时识别窗口
GET  /assistant                     对话智能体窗口（?stage=n 定位阶段）
GET  /api/v1/samples                样例清单（标注为"样例回放"）
GET  /api/v1/samples/{id}/image     样例原图
GET  /api/v1/samples/{id}/crop.png  由模型输入张量生成的裁剪图
GET  /api/v1/status                 运行时、模型哈希、串口状态
GET  /api/v1/config                 阈值与标签
POST /api/v1/infer                  multipart：file / sampleId、requestId、target
GET  /api/v1/k230/ports             串口候选（VID 0x1209 / PID 0xABD1）
POST /api/v1/k230/connect           连接开发板（attach 只读 / start 仅在 0x87 报空闲时发随包固定脚本）
POST /api/v1/k230/disconnect        断开并释放串口
GET  /api/v1/k230/stream            SSE：status / frame / result
GET  /api/v1/agent/config            智能体配置状态（configured / baseUrl / model / 配置文件路径，不含密钥）
POST /api/v1/agent/chat              智能体对话 {message, history, stage, sample}（仅大模型）
POST /api/v1/agent/ask               智能体统一入口：先检索知识库，再按需调用大模型；返回 {reply, engine, sources[]}
```

错误约定：坏图 400、超限 10 MiB 413、`target=k230` 409、跨域 Origin 403、未知样例 404、模型不可用 503。
接口只接受同源访问，不接受任意文件路径，也不接受前端提交的串口命令。
