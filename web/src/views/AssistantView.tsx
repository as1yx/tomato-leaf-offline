import { useMemo } from "react";

import { AssistantPanel } from "../components/AssistantPanel";

// The standalone window of the assistant. The same panel floats on the left
// side of the 3D demonstration.
export function AssistantView() {
  const stageParam = useMemo(() => {
    const raw = new URLSearchParams(window.location.search).get("stage");
    if (raw === null) {
      return null;
    }
    const value = Number(raw);
    return Number.isFinite(value) ? value : null;
  }, []);

  return <AssistantPanel variant="page" stage={stageParam} />;
}
