// Client for the assistant window. The language model key stays on the
// server, the browser only talks to the local API.

export interface KnowledgeState {
  available: boolean;
  files: number;
  chunks: number;
  source: string;
  indexFile: string;
}

export interface AgentState {
  configured: boolean;
  model: string;
  baseUrl: string;
  configFile: string;
  knowledge: KnowledgeState;
}

export interface AgentTurn {
  role: "user" | "assistant";
  text: string;
}

export interface Source {
  path: string;
  start: number;
  end: number;
  kind: string;
  score: number;
}

export interface AgentAnswer {
  reply: string;
  engine: string;
  sources: Source[];
  note?: string;
}

export class AgentError extends Error {
  code: string;
  status: number;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function parseError(response: Response): Promise<AgentError> {
  try {
    const body = await response.json();
    return new AgentError(response.status, body.code ?? "error", body.message ?? response.statusText);
  } catch {
    return new AgentError(response.status, "error", response.statusText);
  }
}

/** Reads the state of the language model and of the knowledge base. */
export async function fetchAgentState(): Promise<AgentState> {
  const response = await fetch("/api/v1/agent/config");
  if (!response.ok) {
    throw await parseError(response);
  }
  return (await response.json()) as AgentState;
}

/** Asks the assistant. The server uses the language model when one is
 *  configured and the indexed project material otherwise. */
export async function askAgent(
  message: string,
  history: AgentTurn[],
  context: { stage: number | null; sample: string },
): Promise<AgentAnswer> {
  const response = await fetch("/api/v1/agent/ask", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      message,
      history: history.map((turn) => ({ role: turn.role, text: turn.text })),
      stage: context.stage,
      sample: context.sample,
    }),
  });
  if (!response.ok) {
    throw await parseError(response);
  }
  const body = await response.json();
  return {
    reply: String(body.reply ?? ""),
    engine: String(body.engine ?? "none"),
    sources: Array.isArray(body.sources) ? (body.sources as Source[]) : [],
    note: body.note ? String(body.note) : undefined,
  };
}
