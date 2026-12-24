interface Props {
  onChoose: (kind: "live" | "demo") => void;
}

interface LeafProps {
  x: number;
  y: number;
  size: number;
  rotate: number;
  fill?: number;
  width?: number;
}

// 一片叶子：卵形、基部偏宽、叶尖收窄、叶柄外伸、叶脉前倾。
// 特意不做上下对称的杏仁形加一条中线——那样会被看成嘴唇。
function Leaf({ x, y, size, rotate, fill = 0.14, width = 2.2 }: LeafProps) {
  const s = size / 100;
  const n = (v: number) => Math.round(v * s * 10) / 10;
  return (
    <g transform={`translate(${x} ${y}) rotate(${rotate})`} strokeWidth={width}>
      <path
        d={`M0 0C${n(18)} ${n(-36)} ${n(60)} ${n(-30)} ${n(100)} 0C${n(64)} ${n(24)} ${n(22)} ${n(30)} 0 0Z`}
        fill="currentColor"
        fillOpacity={fill}
      />
      <path d={`M0 0C${n(28)} ${n(-4)} ${n(62)} ${n(-3)} ${n(94)} ${n(-1)}`} />
      <path
        d={[
          `M${n(20)} ${n(-2)}Q${n(30)} ${n(-14)} ${n(37)} ${n(-20)}`,
          `M${n(42)} ${n(-3)}Q${n(52)} ${n(-13)} ${n(60)} ${n(-19)}`,
          `M${n(64)} ${n(-3)}Q${n(71)} ${n(-9)} ${n(76)} ${n(-10.5)}`,
          `M${n(24)} ${n(-1)}Q${n(32)} ${n(9)} ${n(40)} ${n(15)}`,
          `M${n(46)} ${n(-2)}Q${n(54)} ${n(6)} ${n(62)} ${n(11)}`,
          `M${n(66)} ${n(-2)}Q${n(72)} ${n(3)} ${n(78)} ${n(6)}`,
        ].join("")}
        strokeWidth={Math.max(1, width * 0.62)}
        opacity="0.62"
      />
      <path d={`M0 0C${n(-8)} ${n(1)} ${n(-15)} ${n(6)} ${n(-21)} ${n(13)}`} />
    </g>
  );
}

// Line art of the two ways in. The colour comes from the surrounding
// element, so the drawings follow the palette of the page.
function LiveArt() {
  return (
    <svg viewBox="0 0 240 120" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M22 40V26h16M202 26h16v14M218 80v14h-16M38 94H22V80" />
      <Leaf x={70} y={78} size={104} rotate={-18} fill={0.14} width={2.4} />
      <path d="M36 62H204" strokeDasharray="5 9" strokeWidth="1.8" opacity="0.55" />
    </svg>
  );
}

function DemoArt() {
  return (
    <svg viewBox="0 0 240 120" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="46" y="16" width="118" height="70" rx="10" opacity="0.3" />
      <rect x="60" y="27" width="118" height="70" rx="10" opacity="0.55" />
      <rect x="74" y="38" width="118" height="70" rx="10" fill="currentColor" fillOpacity="0.08" />
      <Leaf x={102} y={88} size={68} rotate={-20} fill={0.16} width={2.2} />
      <circle cx="96" cy="114" r="3" fill="currentColor" />
      <circle cx="112" cy="114" r="3" opacity="0.45" />
      <circle cx="128" cy="114" r="3" opacity="0.45" />
      <circle cx="144" cy="114" r="3" opacity="0.45" />
    </svg>
  );
}

// The first screen of the application: two ways in, nothing else.
export function EntryView({ onChoose }: Props) {
  return (
    <div className="entry">
      <div className="entry-bg" aria-hidden="true">
        <svg viewBox="0 0 400 400" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <Leaf x={40} y={330} size={320} rotate={-30} fill={0.5} width={2} />
        </svg>
      </div>

      <header className="entry-head">
        <p className="eyebrow">番茄叶片健康识别</p>
        <h1>请选择进入方式</h1>
      </header>

      <div className="entry-cards">
        <button type="button" className="entry-card" onClick={() => onChoose("live")}>
          <span className="entry-art"><LiveArt /></span>
          <span className="entry-tag">实战</span>
          <strong>开始实战</strong>
          <span className="entry-text">外接摄像头、本地图片或 K230D 开发板，实时识别叶片。</span>
          <span className="entry-go">进入 →</span>
        </button>
        <button type="button" className="entry-card" onClick={() => onChoose("demo")}>
          <span className="entry-art"><DemoArt /></span>
          <span className="entry-tag">示例</span>
          <strong>观看示例</strong>
          <span className="entry-text">三张样叶走完 8 个阶段的三维演示，看懂分类过程。</span>
          <span className="entry-go">进入 →</span>
        </button>
      </div>

      <p className="hint">进入后左侧有对话智能体（默认收起）；浏览器后退可回到这里重新选择。</p>
    </div>
  );
}
