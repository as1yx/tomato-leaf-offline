package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tomato.local/server/internal/knowledge"
)

// The optional language model of the assistant window. The configuration is
// read from the runtime directory, so the key never reaches the browser.
const (
	agentConfigFile = "agent.json"
	agentTimeout    = 90 * time.Second
	// agentMaxTokens caps the length of an answer. It has to leave room for a
	// thinking model, otherwise the answer is cut off before the text starts.
	agentMaxTokens = 2048
	// agentHistoryLimit keeps the prompt short: only the last turns are sent.
	agentHistoryLimit = 6
)

// AgentConfig is the shape of agent.json.
type AgentConfig struct {
	// BaseURL is the OpenAI compatible endpoint, for example
	// https://api.example.com/v1 .
	BaseURL string `json:"baseUrl"`
	// APIKey is the secret of the endpoint. It stays on the server.
	APIKey string `json:"apiKey"`
	// Model is the name of the model, for example gpt-4o-mini .
	Model string `json:"model"`
	// System replaces the built in system prompt when it is not empty.
	System string `json:"system"`
}

// AgentState is the part of the configuration that the browser may see.
type AgentState struct {
	Configured bool           `json:"configured"`
	Model      string         `json:"model"`
	BaseURL    string         `json:"baseUrl"`
	ConfigFile string         `json:"configFile"`
	Knowledge  KnowledgeState `json:"knowledge"`
}

// KnowledgeState describes the indexed project material.
type KnowledgeState struct {
	Available bool   `json:"available"`
	Files     int    `json:"files"`
	Chunks    int    `json:"chunks"`
	Source    string `json:"source"`
	IndexFile string `json:"indexFile"`
}

// agentConfigPath returns the path of the configuration file.
func (s *Server) agentConfigPath() string {
	return filepath.Join(s.root.Dir, agentConfigFile)
}

// readAgentConfig loads the configuration. A missing file means that the
// assistant runs with the built in rules only.
func (s *Server) readAgentConfig() AgentConfig {
	var cfg AgentConfig
	raw, err := os.ReadFile(s.agentConfigPath())
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return AgentConfig{}
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.Model = strings.TrimSpace(cfg.Model)
	return cfg
}

// agentState describes the configuration without the secret.
func (s *Server) agentState() AgentState {
	cfg := s.readAgentConfig()
	state := AgentState{
		// The key may stay empty: some endpoints need none.
		Configured: cfg.BaseURL != "" && cfg.Model != "",
		Model:      cfg.Model,
		BaseURL:    cfg.BaseURL,
		ConfigFile: s.agentConfigPath(),
		Knowledge: KnowledgeState{
			IndexFile: s.knowledgeIndexPath(),
		},
	}
	if s.knowledge != nil {
		state.Knowledge = KnowledgeState{
			Available: true,
			Files:     s.knowledge.Files,
			Chunks:    len(s.knowledge.Chunks),
			Source:    s.knowledge.Source,
			IndexFile: s.knowledgeIndexPath(),
		}
	}
	return state
}

// handleAgentConfig reports whether a language model is configured.
func (s *Server) handleAgentConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 GET")
		return
	}
	writeJSON(w, http.StatusOK, s.agentState())
}

// shortError keeps the status of a provider failure and drops its payload,
// so that account details never reach the browser.
func shortError(err error) string {
	text := err.Error()
	if index := strings.Index(text, "{"); index > 0 {
		text = strings.TrimSpace(text[:index])
	}
	if len(text) > 120 {
		text = text[:120] + "…"
	}
	return text
}

// knowledgeIndexPath returns the path of the indexed project material.
func (s *Server) knowledgeIndexPath() string {
	return filepath.Join(s.root.Dir, "knowledge", "index.json")
}

// knowledgeSource describes one cited passage.
type knowledgeSource struct {
	Path  string  `json:"path"`
	Start int     `json:"start"`
	End   int     `json:"end"`
	Kind  string  `json:"kind"`
	Score float64 `json:"score"`
}

// knowledgeHits retrieves the passages that match the question.
func (s *Server) knowledgeHits(question string) []knowledge.Hit {
	if s.knowledge == nil {
		return nil
	}
	return s.knowledge.Search(question, 4)
}

// knowledgeSources renders the citations of the retrieved passages.
func (s *Server) knowledgeSources(question string) []knowledgeSource {
	hits := s.knowledgeHits(question)
	out := make([]knowledgeSource, 0, len(hits))
	for _, hit := range hits {
		out = append(out, knowledgeSource{
			Path:  hit.Chunk.Path,
			Start: hit.Chunk.Start,
			End:   hit.Chunk.End,
			Kind:  hit.Chunk.Kind,
			Score: hit.Score,
		})
	}
	return out
}

// knowledgeContext renders the relevant lines of the material for the
// language model. Only the matching lines are sent, which keeps the prompt
// short and the citations exact.
func (s *Server) knowledgeContext(question string) string {
	hits := s.knowledgeHits(question)
	if len(hits) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 项目资料要点（来自本项目的文件，回答必须以此为依据，并注明文件名与行号）\n")
	if lines := s.knowledge.Focus(question, hits, 12); len(lines) > 0 {
		for i, line := range lines {
			fmt.Fprintf(&b, "\n【%d】%s:%d\n%s\n", i+1, line.Path, line.Line, line.Text)
		}
		return b.String()
	}
	for i, hit := range hits {
		fmt.Fprintf(&b, "\n【%d】%s 第 %d-%d 行\n%s\n",
			i+1, hit.Chunk.Path, hit.Chunk.Start, hit.Chunk.End, clip(hit.Chunk.Text, 600))
	}
	return b.String()
}

// knowledgeAnswer answers with the lines of the material that match the
// question. It is the offline fallback when no language model is configured.
func (s *Server) knowledgeAnswer(question string) (string, []knowledgeSource, bool) {
	hits := s.knowledgeHits(question)
	if len(hits) == 0 {
		return "", nil, false
	}
	if lines := s.knowledge.Focus(question, hits, 8); len(lines) > 0 {
		var b strings.Builder
		b.WriteString("根据项目资料，相关的要点如下（未接入语言模型，这里按原文要点摘录）：\n\n")
		sources := make([]knowledgeSource, 0, len(lines))
		for i, line := range lines {
			fmt.Fprintf(&b, "【%d】%s:%d\n%s\n\n", i+1, line.Path, line.Line, line.Text)
			sources = append(sources, knowledgeSource{
				Path: line.Path, Start: line.Line, End: line.Line,
				Kind: line.Kind, Score: line.Score,
			})
		}
		return b.String(), sources, true
	}
	var b strings.Builder
	b.WriteString("根据项目资料检索到以下内容（未接入语言模型，这里给出原文摘录）：\n\n")
	for i, hit := range hits {
		fmt.Fprintf(&b, "【%d】%s 第 %d-%d 行\n%s\n\n",
			i+1, hit.Chunk.Path, hit.Chunk.Start, hit.Chunk.End, clip(hit.Chunk.Text, 800))
	}
	return b.String(), s.knowledgeSources(question), true
}

// clip shortens a passage at a line boundary.
func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := text[:limit]
	if index := strings.LastIndex(cut, "\n"); index > limit/2 {
		cut = cut[:index]
	}
	return cut + "\n…"
}

// agentMessage is one turn of the conversation.
type agentMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// agentChatRequest is the body of a chat request.
type agentChatRequest struct {
	Message string         `json:"message"`
	History []agentMessage `json:"history"`
	Stage   *int           `json:"stage"`
	Sample  string         `json:"sample"`
}

// handleAgentChat forwards the question to the configured language model.
func (s *Server) handleAgentChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 POST")
		return
	}
	cfg := s.readAgentConfig()
	if cfg.BaseURL == "" || cfg.Model == "" {
		writeError(w, http.StatusServiceUnavailable, "agent_not_configured",
			"未配置语言模型，请在 "+s.agentConfigPath()+" 写入 baseUrl 与 model")
		return
	}
	var body agentChatRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if strings.TrimSpace(body.Message) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "问题不能为空")
		return
	}
	reply, err := s.callAgent(cfg, body)
	if err != nil {
		writeError(w, http.StatusBadGateway, "agent_failed", shortError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reply": reply, "engine": cfg.Model})
}

// handleAgentAsk answers with the language model when one is configured and
// with the indexed project material otherwise.
func (s *Server) handleAgentAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 POST")
		return
	}
	var body agentChatRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if strings.TrimSpace(body.Message) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "问题不能为空")
		return
	}
	cfg := s.readAgentConfig()
	// The key may be empty: the endpoint is called without an authorization
	// header and the knowledge answer takes over when it refuses.
	if cfg.BaseURL != "" && cfg.Model != "" {
		reply, err := s.callAgent(cfg, body)
		if err == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"reply":   reply,
				"engine":  cfg.Model,
				"sources": s.knowledgeSources(body.Message),
			})
			return
		}
		answer, sources, ok := s.knowledgeAnswer(body.Message)
		if ok {
			writeJSON(w, http.StatusOK, map[string]any{
				"reply":   answer,
				"engine":  "knowledge",
				"sources": sources,
				"note":    "语言模型不可用：" + shortError(err),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"reply":   "",
			"engine":  "none",
			"sources": []knowledgeSource{},
			"note":    shortError(err),
		})
		return
	}
	answer, sources, ok := s.knowledgeAnswer(body.Message)
	if ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"reply":   answer,
			"engine":  "knowledge",
			"sources": sources,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reply":   "",
		"engine":  "none",
		"sources": []knowledgeSource{},
	})
}

// chatCompletion is the request shape of the OpenAI compatible endpoint.
type chatCompletion struct {
	Model       string      `json:"model"`
	Messages    []agentTurn `json:"messages"`
	Stream      bool        `json:"stream"`
	Temperature float64     `json:"temperature,omitempty"`
	MaxTokens   int         `json:"max_tokens,omitempty"`
}

// agentTurn is one message of the completion request.
type agentTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// callAgent sends the question and returns the answer of the model.
func (s *Server) callAgent(cfg AgentConfig, body agentChatRequest) (string, error) {
	payload := chatCompletion{
		Model:     cfg.Model,
		Stream:    false,
		MaxTokens: agentMaxTokens,
		Messages:  s.agentTurns(cfg, body),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	endpoint := cfg.BaseURL
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	request.Header = agentHeaders(cfg)
	client := &http.Client{Timeout: agentTimeout}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("无法连接语言模型: %v", err)
	}
	defer response.Body.Close()
	bodyRaw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("语言模型返回 %d: %s", response.StatusCode, strings.TrimSpace(string(bodyRaw)))
	}
	var answer struct {
		Choices []struct {
			Message      agentTurn `json:"message"`
			FinishReason string    `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(bodyRaw, &answer); err != nil {
		return "", fmt.Errorf("无法解析语言模型的回答: %v", err)
	}
	if len(answer.Choices) == 0 {
		return "", fmt.Errorf("语言模型没有返回内容")
	}
	content := strings.TrimSpace(answer.Choices[0].Message.Content)
	if content == "" {
		return "", fmt.Errorf("语言模型没有返回正文（finish_reason=%s）", answer.Choices[0].FinishReason)
	}
	return content, nil
}

// agentHeaders builds the request headers of the model call. An empty key
// sends no authorization header, so that an endpoint which needs no key can
// be used. OpenRouter is addressed with its two optional attribution headers.
func agentHeaders(cfg AgentConfig) http.Header {
	headers := http.Header{}
	headers.Set("Content-Type", "application/json")
	if strings.TrimSpace(cfg.APIKey) != "" {
		headers.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	if strings.Contains(strings.ToLower(cfg.BaseURL), "openrouter.ai") {
		headers.Set("HTTP-Referer", "http://127.0.0.1:8080")
		headers.Set("X-Title", "番茄叶片健康识别")
	}
	return headers
}

// agentTurns builds the message list. The system prompt carries the ground
// truth of the application so that the model cannot invent scores.
func (s *Server) agentTurns(cfg AgentConfig, body agentChatRequest) []agentTurn {
	system := cfg.System
	if strings.TrimSpace(system) == "" {
		system = defaultAgentSystem
	}
	prompt := system + "\n\n" + s.agentContext(body)
	if passage := s.knowledgeContext(body.Message); passage != "" {
		prompt += "\n\n" + passage
	}
	turns := []agentTurn{{Role: "system", Content: prompt}}
	history := body.History
	if len(history) > agentHistoryLimit {
		history = history[len(history)-agentHistoryLimit:]
	}
	for _, item := range history {
		role := "user"
		if item.Role == "assistant" {
			role = "assistant"
		}
		if strings.TrimSpace(item.Text) == "" {
			continue
		}
		turns = append(turns, agentTurn{Role: role, Content: item.Text})
	}
	turns = append(turns, agentTurn{Role: "user", Content: body.Message})
	return turns
}

// agentContext renders the facts of the application for the model.
func (s *Server) agentContext(body agentChatRequest) string {
	var b strings.Builder
	b.WriteString("## 应用事实（唯一可信来源，回答必须与这里一致）\n")
	b.WriteString("- 输入：短边居中正方形裁剪 → 224×224，R/G/B 三个平面，数值保持 0–255。\n")
	b.WriteString("- 一级模型：health 模型输出两个 logits，softmax 第二项为异常分数 p，阈值 p ≥ 0.38 判异常。\n")
	b.WriteString("- 二级模型：只有异常才进入 symptoms 模型，输出病变分数 q，阈值 q ≥ 0.50 判病变，否则判枯萎。\n")
	b.WriteString("- 三个样例的实测值（随包记录的样例回放）：\n")
	for _, sample := range s.samples {
		q := "未触发二级"
		if sample.Lesion != nil {
			q = fmt.Sprintf("%.6f", *sample.Lesion)
		}
		fmt.Fprintf(&b, "  - %s（%s）：p=%.6f，q=%s，判定=%s，logits=%v\n",
			sample.Name, sample.ID, sample.Unhealthy, q, sample.Label, sample.Logits)
	}
	b.WriteString("- 演示的 8 个阶段：原叶、裁剪、通道、展开、像素、卷积、特征、判定。\n")
	b.WriteString("- 卷积面板是教学核（每行 [-1,0,1]）的原理示意，特征图是示意特征图，都不是真实网络的中间激活。\n")
	b.WriteString("- K230D 端由板载模型判定并回传画面与分数，电脑端不重复分类；本交接不向开发板写入文件。\n")
	if body.Stage != nil && *body.Stage >= 0 && *body.Stage < 8 {
		fmt.Fprintf(&b, "- 用户当前停在第 %d 阶段。\n", *body.Stage+1)
	}
	if body.Sample != "" {
		fmt.Fprintf(&b, "- 用户当前查看的样例是 %s。\n", body.Sample)
	}
	return b.String()
}

// defaultAgentSystem is the built in system prompt of the assistant.
const defaultAgentSystem = `你是"番茄叶片健康识别"离线演示的解说助手。

规则：
1. 只回答与这个演示有关的问题：样例分数与判定、模型结构与级联阈值、预处理口径、卷积与特征图的示意性质、演示的 8 个阶段、实时识别与 K230D 的行为。
2. 分数、阈值、标签只能来自系统给出的应用事实。不要编造分数、耗时、帧率或占用率。
3. 区分实测与示意：卷积是教学核的原理示意，特征图是示意特征图，样例数值是随包记录的样例回放而非实时推理。
4. 回答用中文，简洁直接，先给结论再给必要依据；不要使用 Markdown 表格。
5. 不确定时说明这是演示口径，而不是编一个数字。
6. 如果回答用到了"项目资料片段"，要说明依据的文件名；片段里没有的内容就说不知道。`
