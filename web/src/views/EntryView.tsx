interface Props {
  onChoose: (kind: "live" | "demo") => void;
}

// Line art of the two ways in. The colour comes from the surrounding
// element, so the drawings follow the palette of the page.
function LiveArt() {
  return (
    <svg viewBox="0 0 240 120" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M22 40V26h16M202 26h16v14M218 80v14h-16M38 94H22V80" />
      <path d="M78 60Q120 22 162 60Q120 98 78 60Z" fill="currentColor" fillOpacity="0.14" />
      <path d="M78 60H162" />
      <path d="M104 60l14-14M120 60l14-14M136 60l12-12M104 60l14 14M120 60l14 14M136 60l12 12" strokeWidth="1.6" opacity="0.6" />
      <path d="M36 60H204" strokeDasharray="5 9" strokeWidth="1.8" opacity="0.55" />
    </svg>
  );
}

function DemoArt() {
  return (
    <svg viewBox="0 0 240 120" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="46" y="16" width="118" height="70" rx="10" opacity="0.3" />
      <rect x="60" y="27" width="118" height="70" rx="10" opacity="0.55" />
      <rect x="74" y="38" width="118" height="70" rx="10" fill="currentColor" fillOpacity="0.08" />
      <path d="M104 73Q133 48 162 73Q133 98 104 73Z" fill="currentColor" fillOpacity="0.16" />
      <path d="M104 73H162" strokeWidth="1.8" />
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
        <svg viewBox="0 0 400 400" fill="none" stroke="currentColor" strokeWidth="2">
          <path d="M40 200Q200 40 360 200Q200 360 40 200Z" fill="currentColor" fillOpacity="0.5" />
          <path d="M40 200H360" />
          <path d="M120 200l50-58M200 200l50-58M280 200l40-48M120 200l50 58M200 200l50 58M280 200l40 48" />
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
