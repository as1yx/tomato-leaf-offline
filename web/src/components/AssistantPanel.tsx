import { useCallback, useEffect, useRef, useState } from "react";

import { fetchSamples, type SampleInfo } from "../lib/api";
import { softmax2 } from "../lib/convolve";
import { STAGE_TITLES, STAGE_TEXT } from "../lib/stages";
import { askAgent, fetchAgentState, type AgentState, type AgentTurn, type Source } from "../lib/agent";

interface Message extends AgentTurn {
  fallback?: boolean;
  sources?: Source[];
}

interface Props {
  // "page" fills the window, "float" is the floating panel of the 3D demo.
  variant?: "page" | "float";
  // The stage and the sample the user is looking at.
  stage?: number | null;
  sample?: string;
}

// 本地规则：离线回答演示、样例与模型口径的问题，不调用外部模型。
// 命中规则时直接给结论，不再走检索。
function ruleAnswer(question: string, samples: SampleInfo[], stageParam: number | null): string | null {
  const q = question.toLowerCase();

  const describeSample = (sample: SampleInfo): string => {
    const logits1 = sample.logits[0] ?? [0, 0];
    const p = softmax2(logits1[0], logits1[1]);
    const abnormal = p >= 0.38;
    const logits2 = abnormal ? sample.logits[1] ?? null : null;
    const qv = logits2 ? softmax2(logits2[0], logits2[1]) : null;
    const label = abnormal ? (qv !== null && qv >= 0.5 ? "病变" : "枯萎") : "健康";
    return (
      sample.name + "：一级异常分数 p=" + p.toFixed(6) +
      (qv === null ? "（低于 0.38，未进入二级）" : "，二级病变分数 q=" + qv.toFixed(6)) +
      "，判定为" + label + "。这是随包记录的实测值，不是实时推理。"
    );
  };

  if (/(健康|healthy)/.test(q)) {
    const s = samples.find((item) => item.id === "healthy");
    return s ? describeSample(s) : null;
  }
  if (/(枯萎|wilt)/.test(q)) {
    const s = samples.find((item) => item.id === "wilt");
    return s ? describeSample(s) : null;
  }
  if (/(病变|lesion)/.test(q)) {
    const s = samples.find((item) => item.id === "lesion");
    return s ? describeSample(s) : null;
  }
  if (/(样例|分数|结果|三个|所有)/.test(q)) {
    return samples.length ? samples.map(describeSample).join("\n\n") : null;
  }
  if (/(阈值|threshold|0\.38|0\.5)/.test(q)) {
    return "级联判断有两个阈值：一级健康模型的异常分数 p 与 0.38 比较，达到即判异常并进入二级；二级模型的病变分数 q 与 0.50 比较，达到判病变，否则判枯萎。";
  }
  if (/(模型|结构|mobilenet|级联|原理)/.test(q) && !/(量化|剪枝|压缩|板端|卡死|项目)/.test(q)) {
    return "PC 端是两个 MobileNetV2 分类头做级联：输入是 224×224 的 RGB 张量（数值保持 0–255）；一级 tomato.onnx 先区分健康/异常，只有异常才进入二级 symptoms.onnx 区分枯萎/病变。K230D 端是板载 UINT8 双模型，画面与分数由板端回传，电脑端不重复分类。";
  }
  if (/(阶段|步骤|演示|现在|stage)/.test(q) && !/(项目|板端|卡死|量化)/.test(q)) {
    if (stageParam !== null && stageParam >= 0 && stageParam < STAGE_TITLES.length) {
      return "当前是第 " + (stageParam + 1) + " 阶段「" + STAGE_TITLES[stageParam] + "」：" + STAGE_TEXT[stageParam];
    }
    return STAGE_TITLES.map((title, index) => (index + 1) + ". " + title + " — " + STAGE_TEXT[index]).join("\n\n");
  }
  if (/(裁剪|预处理|224)/.test(q) && !/(项目|板端|量化)/.test(q)) {
    return "预处理是短边居中正方形裁剪，再线性缩放到 224×224，逐像素写入 R、G、B 三个平面，数值保持 0–255，不再除以 255。这是居中裁剪，不是精确的叶片分割。";
  }
  if (/(卷积|kernel|核)/.test(q) && !/(项目|板端|量化)/.test(q)) {
    return "演示里的卷积是教学核（每行 [-1,0,1]，步长 1，无填充，224×224 输入得到 222×222 输出），用来展示逐格相乘求和的原理，标注为原理示意，不是真实网络的中间激活。";
  }
  return null;
}

// groupSources merges the cited lines of one file into a single short label.
function groupSources(sources: Source[]): { path: string; file: string; from: number; to: number }[] {
  const merged = new Map<string, { from: number; to: number }>();
  for (const source of sources) {
    const from = Math.min(source.start, source.end);
    const to = Math.max(source.start, source.end);
    const current = merged.get(source.path);
    if (current) {
      current.from = Math.min(current.from, from);
      current.to = Math.max(current.to, to);
    } else {
      merged.set(source.path, { from, to });
    }
  }
  return Array.from(merged.entries()).map(([path, range]) => ({
    path,
    file: path.split("/").pop() ?? path,
    from: range.from,
    to: range.to,
  }));
}

const idleAnswer =
  "我能回答两类问题：这个演示本身的分数、模型结构、级联阈值、预处理和各个阶段；以及本项目资料里的历史与结论——" +
  "资料库覆盖了板端部署、卡死排查、量化与剪枝方案、文件清单和实测指标。比如问「板端为什么会卡死」或「模型怎么压缩后传到板子上」。";

export function AssistantPanel({ variant = "page", stage = null, sample = "" }: Props) {
  const float = variant === "float";
  const [samples, setSamples] = useState<SampleInfo[]>([]);
  const [agent, setAgent] = useState<AgentState | null>(null);
  const [busy, setBusy] = useState(false);
  // The floating panel starts folded, so that it never covers the scene.
  const [open, setOpen] = useState(!float);
  const [messages, setMessages] = useState<Message[]>([
    {
      role: "assistant",
      text: float
        ? "我是这个番茄叶片识别项目的解说助手。可以问我样例分数与阶段，也可以问项目资料里的历史与结论。"
        : "你好，我是这个番茄叶片识别项目的解说助手。我既能回答演示本身的分数、模型与阶段，也能检索项目资料回答开发过程中的问题。",
    },
  ]);
  const [input, setInput] = useState("");
  const listRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    fetchSamples().then(setSamples).catch(() => {});
    fetchAgentState().then(setAgent).catch(() => {});
  }, []);

  useEffect(() => {
    const list = listRef.current;
    if (list) {
      list.scrollTop = list.scrollHeight;
    }
  }, [messages, busy]);

  const send = useCallback(
    async (text: string) => {
      const trimmed = text.trim();
      if (!trimmed || busy) {
        return;
      }
      const history: AgentTurn[] = messages.map((item) => ({ role: item.role, text: item.text }));
      setMessages((prev) => [...prev, { role: "user", text: trimmed }]);
      setInput("");
      setBusy(true);
      const rule = ruleAnswer(trimmed, samples, stage);
      let reply = "";
      let fallback = false;
      let sources: Source[] = [];
      if (rule !== null) {
        reply = rule;
        fallback = true;
      } else {
        try {
          const answer = await askAgent(trimmed, history, {
            stage,
            sample: sample || (samples.length ? samples[0].id : ""),
          });
          if (answer.reply.trim()) {
            reply = answer.reply;
            sources = answer.sources;
            fallback = answer.engine === "knowledge";
            if (answer.note) {
              reply += "\n\n（" + answer.note + "）";
            }
          } else {
            reply = idleAnswer + (answer.note ? "\n\n（" + answer.note + "）" : "");
            fallback = true;
          }
        } catch (err) {
          reply = idleAnswer + "\n\n（知识库与语言模型都不可用：" + (err as Error).message + "）";
          fallback = true;
        }
      }
      setMessages((prev) => [...prev, { role: "assistant", text: reply, fallback, sources }]);
      setBusy(false);
    },
    [busy, messages, samples, stage, sample],
  );

  const badge = agent === null
    ? "检查配置中"
    : agent.configured
      ? agent.model + " · 已配置"
      : "本地规则 · 离线";
  const knowledge = agent?.knowledge;
  const knowledgeBadge = knowledge?.available
    ? "知识库 " + knowledge.files + " 文件 · " + knowledge.chunks + " 片段"
    : "知识库未建立";

  const head = (
    <header className="assistant-head">
      <div>
        <p className="eyebrow">{float ? "悬浮窗" : "对话智能体"}</p>
        <h1>演示解说助手</h1>
      </div>
      <div className="assistant-badges">
        <span className="assistant-badge">{badge}</span>
        <span className={"assistant-badge " + (knowledge?.available ? "ok" : "off")}>{knowledgeBadge}</span>
        {float ? (
          <button
            type="button"
            className="chip"
            onClick={() => setOpen((value) => !value)}
            aria-label={open ? "收起对话窗" : "展开对话窗"}
          >
            {open ? "收起" : "展开"}
          </button>
        ) : null}
      </div>
    </header>
  );

  const hint = float ? null : (
    <p className="assistant-hint">
      {knowledge?.available ? (
        <>已索引项目资料：<code>{knowledge.files}</code> 个文件、<code>{knowledge.chunks}</code> 个片段，
        来源 <code>{knowledge.source}</code>；提问时自动检索并附上出处。 </>
      ) : (
        <>尚未建立项目知识库，问到资料细节时会退回到本地规则回答。 </>
      )}
      {agent && !agent.configured ? (
        <>要接入你自己的语言模型，把 baseUrl、apiKey、model 写进服务端配置文件 <code>{agent.configFile}</code>
          （参考同目录的 agent.example.json），保存后本窗口立即生效；API Key 只保存在服务端，不会下发到浏览器。</>
      ) : null}
    </p>
  );

  const body = (
    <>
      <div className="assistant-body" ref={listRef}>
        {messages.map((message, index) => (
          <div key={index} className={"assistant-msg " + (message.role === "user" ? "user" : "bot")}>
            {message.text.split("\n\n").map((para, i) => (
              <p key={i}>{para}</p>
            ))}
            {message.sources && message.sources.length > 0 ? (
              <div className="assistant-sources">
                {groupSources(message.sources).map((group) => (
                  <span
                    key={group.path}
                    className="assistant-src"
                    title={group.path + ":" + group.from + "-" + group.to}
                  >
                    {group.file}:{group.from === group.to ? group.from : group.from + "-" + group.to}
                  </span>
                ))}
              </div>
            ) : null}
          </div>
        ))}
        {busy && <div className="assistant-msg bot">正在检索项目资料…</div>}
      </div>

      <div className="assistant-quick">
        {[
          "三个样例的分数",
          "模型是怎么级联的",
          "板端为什么会卡死",
          "模型怎么压缩后传到板子上",
          "现在这个阶段在做什么",
        ].map((q) => (
          <button key={q} type="button" className="chip" onClick={() => void send(q)}>
            {q}
          </button>
        ))}
      </div>

      <form
        className="assistant-input"
        onSubmit={(event) => {
          event.preventDefault();
          void send(input);
        }}
      >
        <input
          type="text"
          value={input}
          onChange={(event) => setInput(event.target.value)}
          placeholder="问关于样例、模型、阈值、演示阶段或项目资料的问题…"
          aria-label="提问"
        />
        <button type="submit" className="primary" disabled={busy}>发送</button>
      </form>
    </>
  );

  if (float) {
    return (
      <aside className={"assistant assistant-float" + (open ? "" : " collapsed")} aria-label="对话智能体">
        {open ? (
          <>
            {head}
            {body}
          </>
        ) : (
          <div className="assistant-float-bar">
            <span className="assistant-float-title">对话智能体</span>
            <button type="button" className="chip" onClick={() => setOpen(true)} aria-label="展开对话窗">
              展开
            </button>
          </div>
        )}
      </aside>
    );
  }

  return (
    <div className="assistant">
      {head}
      {hint}
      {body}
    </div>
  );
}
