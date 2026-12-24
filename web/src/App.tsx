import { Suspense, lazy, useEffect, useState } from "react";

import { EntryView } from "./views/EntryView";
import { LiveView } from "./views/LiveView";
import { AssistantView } from "./views/AssistantView";

// The 3D demonstration pulls in Three.js, so it is loaded on demand. The
// other windows stay small and start immediately.
const DemoView = lazy(() =>
  import("./views/DemoView").then((module) => ({ default: module.DemoView })),
);

type Choice = "live" | "demo";

const CHOICE_KEY = "tomato-entry";

function currentPath(): string {
  return window.location.pathname.replace(/\/+$/, "") || "/";
}

function readChoice(): Choice | null {
  try {
    const stored = window.sessionStorage.getItem(CHOICE_KEY);
    return stored === "live" || stored === "demo" ? stored : null;
  } catch {
    return null;
  }
}

export function App() {
  const [path, setPath] = useState(currentPath());
  const [choice, setChoice] = useState<Choice | null>(readChoice);

  useEffect(() => {
    const onPop = () => setPath(currentPath());
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);

  const choose = (kind: Choice) => {
    try {
      window.sessionStorage.setItem(CHOICE_KEY, kind);
    } catch {
      // A private window may refuse the storage; the page still opens.
    }
    setChoice(kind);
    const target = kind === "live" ? "/live" : "/demo";
    window.history.pushState({}, "", target);
    setPath(target);
  };

  if (path === "/assistant") {
    return <AssistantView />;
  }
  // The first screen is the choice between the two ways in.
  if (choice === "demo" && path === "/demo") {
    return (
      <Suspense fallback={<div className="notice">正在加载三维演示…</div>}>
        <DemoView />
      </Suspense>
    );
  }
  if (choice === "live" && path === "/live") {
    return <LiveView />;
  }
  return <EntryView onChoose={choose} />;
}
