# 3D 演示重构 · 子代理契约（写入于 D:\frontss\app\web）

## 目标
把 /demo 重写为 React Three Fiber 的全屏 8 阶段三维识别演示；新增 /assistant 对话智能体窗口；保留 /live 与所有 API、模型、阈值、配色。

## 技术
- three@0.188 + @react-three/fiber@9.8.2（已安装，不要用外部 CDN）。
- React 19.2 + TS 5.9 + Vite 7。
- 渲染：<Canvas shadows dpr=[1,2]>；ambientLight + directionalLight(castShadow) + spotLight；接收阴影的地面圆盘。
- 相机用自定义轨道控制（不用 drei）：鼠标拖动=旋转 theta/phi；滚轮=缩放 radius；触摸单指=旋转、双指=捏合缩放；松开空闲 3s 后弹簧回正；每帧插值（弹性）。
- 禁止：每个像素一个 Mesh。像素网格用 InstancedMesh。特征图堆叠用若干 Mesh/InstancedMesh。

## 纹理与资源
- lib/textures.ts 已提供 loadChannels(url)：从模型输入图读真实像素，生成 full/red/green/blue 四张 CanvasTexture + 真实通道数组 + 缩略图；releaseChannels() 负责释放。
- 换样图时：先 releaseChannels(旧)，再加载新；Canvas 的 key 用 sample.id 强制重建以释放几何体/材质。
- R/G/B 通道必须用真实像素值（红通道只剩红色分量），禁止原图叠加颜色滤镜。

## 8 个阶段（stage 0..7，STAGE_TITLES 在 lib/stages.ts）
0 原叶：原图卡片三维悬浮，轻微呼吸浮动，鼠标跟随视差。
1 裁剪：卡片中心出现裁剪框，框内部分抬起并缩放到代表 224×224 的大小。
2 通道：输入卡淡化为 R、G、B 三张真实通道纹理并排悬浮。
3 展开：三张通道卡沿 Z 轴立体分开；点击某张可聚焦放大，再点空白复位；支持拖动/缩放/回正。
4 像素：把通道图的一块放大成像素网格（InstancedMesh 立方体，颜色=真实像素值），悬停显示数值。
5 卷积：输入网格 + 一个半透明三维卷积核（每行 [-1,0,1]）沿网格滑动；侧板/浮层实时显示当前 3×3 区域、乘积、求和、输出值，输出特征图逐步点亮。标注"教学卷积核·原理示意"。
6 特征：MobileNetV2 逐层特征提取，用 3-4 层示意特征图立体堆叠，越往后越小越抽象。必须标注"示意特征图，非真实网络激活"。
7 判定：级联判断。用 sample.logits 做真实 softmax：一级 logits → p=softmax 第二项；p≥0.38 进入二级；二级 logits → q；q≥0.50 病变否则枯萎。用三维双通道卡片/柱状对比展示两个分数与阈值线。结论用真实分数。

## 交互规则
- 任一拖动/缩放/聚焦/悬停交互都会调用 pause() 暂停自动推进；点"继续"或 5 秒无操作后恢复（手动继续优先）。
- 顶部一条极细进度条 + 8 个阶段的点状指示；点击指示点或按 1..8（避开输入框）切阶段；空格暂停/继续；R 重播；←/→ 切阶段。
- 样图切换 1/2/3（健康/枯萎/病变）键 + 右上角胶囊按钮。
- 主体内容约占屏幕 70%，边栏极简；不要页码、翻页箭头、目录、讲稿、全屏按钮。
- 配色沿用 --bg:#f6f6ed、--ink:#103932、--jade:#08734f、--accent:#c6f585、--rust:#ac482b；风格干净、有空间感，不要后台管理系统风。
- prefers-reduced-motion：禁用弹簧/漂浮，退化为平面静态展示。

## 对话智能体窗口（/assistant）
- 简洁聊天界面，本地规则引擎回答三类问题：(1) 三个样例与其实测分数/判定；(2) 模型结构（MobileNetV2 两级级联、输入 224×224、阈值 0.38/0.50）；(3) 当前演示阶段在做什么（接收 ?stage=n 或显示全部阶段说明）。
- 顶部标注"本地规则问答，不联网、不调用外部大模型"。
- 不新增网络请求；数据来自 fetchSamples() 与常量。

## 路由
- App.tsx：/demo → 新演示；/live → 保留；/assistant → 新窗口；/ → 落地页加入三个入口。

## 验收（子代理必须自己做）
- npm test 通过；npm run build 通过（tsc --noEmit && vite build）。
- 输出改动文件清单 + 每个文件的要点；不要提交 git。
- 不得改 server/、runtime/、模型文件、阈值、API。

## 现有可复用
- lib/api.ts：fetchSamples() 返回 samples[{id,name,imageUrl,cropUrl,unhealthy,lesion,logits,inputSha256}]。
- lib/convolve.ts：TEACHING_KERNEL、convolveBlock、convolveSteps、SELF_CHECKS、neighbourhood、softmax2。
- lib/textures.ts、lib/stages.ts：已就绪。
- styles.css：配色变量与 chip/primary/notice 等基础类，可追加新样式，保留现有变量。
