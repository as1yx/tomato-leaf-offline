import { useEffect, useRef, useState } from "react";

interface LayerStackProps {
  imageUrl: string;
  expanded: boolean;
  onToggle: () => void;
  tilt: number;
  onTiltChange: (tilt: number) => void;
  reducedMotion: boolean;
}

const CHANNELS = [
  { key: "R", label: "R 通道", color: "#e4574f" },
  { key: "G", label: "G 通道", color: "#3fb27f" },
  { key: "B", label: "B 通道", color: "#4b7bec" },
] as const;

/**
 * Shows the three colour channels of the model input as layers that can be
 * unfolded along the depth axis. A tap unfolds them, a drag tilts them by up
 * to eight degrees and the tilt returns to zero when the pointer is released.
 */
export function LayerStack({
  imageUrl,
  expanded,
  onToggle,
  tilt,
  onTiltChange,
  reducedMotion,
}: LayerStackProps) {
  const [dragging, setDragging] = useState(false);
  const startX = useRef(0);
  const startTilt = useRef(0);
  const moved = useRef(false);

  useEffect(() => {
    if (!dragging || reducedMotion) {
      return;
    }
    const release = () => {
      setDragging(false);
      onTiltChange(0);
    };
    window.addEventListener("pointerup", release);
    window.addEventListener("pointercancel", release);
    return () => {
      window.removeEventListener("pointerup", release);
      window.removeEventListener("pointercancel", release);
    };
  }, [dragging, onTiltChange, reducedMotion]);

  const onPointerDown = (event: React.PointerEvent<HTMLDivElement>) => {
    if (reducedMotion) {
      return;
    }
    event.currentTarget.setPointerCapture(event.pointerId);
    startX.current = event.clientX;
    startTilt.current = tilt;
    moved.current = false;
    setDragging(true);
  };

  const onPointerMove = (event: React.PointerEvent<HTMLDivElement>) => {
    if (!dragging || reducedMotion) {
      return;
    }
    const dx = event.clientX - startX.current;
    if (Math.abs(dx) > 4) {
      moved.current = true;
    }
    const next = startTilt.current + (dx / 14) * 8;
    onTiltChange(Math.max(-8, Math.min(8, next)));
  };

  const onPointerUp = () => {
    if (!dragging) {
      return;
    }
    setDragging(false);
    if (!moved.current) {
      onToggle();
    }
    onTiltChange(0);
  };

  if (reducedMotion) {
    return (
      <div className="layers flat">
        <p className="hint">系统启用了减少动态效果，已切换为平面显示。</p>
        {CHANNELS.map((channel) => (
          <figure key={channel.key} className="layer flat-layer">
            <div className="layer-image">
              <img src={imageUrl} alt={channel.label + " 平面"} />
              <span className="tint" style={{ background: channel.color }} />
            </div>
            <figcaption>{channel.label}</figcaption>
          </figure>
        ))}
      </div>
    );
  }

  return (
    <div
      className={
        "layers " + (expanded ? "expanded" : "collapsed") + (dragging ? " dragging" : "")
      }
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerUp}
      role="button"
      tabIndex={0}
      aria-label="RGB 通道层，轻触展开，拖动倾斜"
      onKeyDown={(event) => {
        if (event.key === "ArrowLeft") {
          event.stopPropagation();
          event.preventDefault();
          onTiltChange(Math.max(-8, tilt - 1));
        } else if (event.key === "ArrowRight") {
          event.stopPropagation();
          event.preventDefault();
          onTiltChange(Math.min(8, tilt + 1));
        } else if (event.key === "Enter" || event.key === " ") {
          event.stopPropagation();
          event.preventDefault();
          onToggle();
        }
      }}
    >
      <div className="stage" style={{ transform: "rotateY(" + tilt + "deg)" }}>
        {CHANNELS.map((channel, index) => {
          const depth = expanded ? (2 - index) * 46 : 0;
          const shift = expanded ? (2 - index) * 26 : 0;
          return (
            <figure
              key={channel.key}
              className="layer"
              style={{
                transform: "translate3d(" + shift + "px, 0, " + depth + "px)",
                zIndex: 10 - index,
              }}
            >
              <div className="layer-image">
                <img src={imageUrl} alt="" aria-hidden="true" />
                <span className="tint" style={{ background: channel.color }} />
              </div>
              <figcaption>{channel.label}</figcaption>
            </figure>
          );
        })}
      </div>
      <p className="hint">
        {expanded ? "已展开：轻触可收起" : "轻触展开三层通道，拖动可倾斜 ±8°"} · 键盘 ← → 倾斜，Enter 展开或收起
      </p>
    </div>
  );
}
