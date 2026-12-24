// Package api implements the local HTTP contract of the application.
//
// Every endpoint lives under /api/v1, speaks UTF-8 JSON and only accepts
// same origin requests.
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tomato.local/server/internal/assets"
	"tomato.local/server/internal/board"
	"tomato.local/server/internal/knowledge"
	"tomato.local/server/internal/model"
	"tomato.local/server/internal/ort"
	"tomato.local/server/internal/vision"
)

// Limits of the API.
const (
	MaxUploadBytes = 10 << 20 // 10 MiB
	MaxImagePixels = 40_000_000
)

// Server serves the API and the built frontend.
type Server struct {
	root       assets.Root
	cascade    *model.Cascade
	runtime    *ort.Runtime
	hub        *board.Hub
	webDir     string
	samples    []assets.Sample
	crops      map[string][]byte
	knowledge  *knowledge.Index
	verified   bool
	verifyNote string
	started    time.Time
}

// Options configures the server.
type Options struct {
	Root     assets.Root
	Cascade  *model.Cascade
	Runtime  *ort.Runtime
	WebDir   string
	Verified bool
	Note     string
}

// New creates the server and prepares the sample metadata.
func New(opts Options) (*Server, error) {
	samples, err := opts.Root.LoadSamples()
	if err != nil {
		return nil, err
	}
	s := &Server{
		root:       opts.Root,
		cascade:    opts.Cascade,
		runtime:    opts.Runtime,
		hub:        board.NewHub(),
		webDir:     opts.WebDir,
		samples:    samples,
		crops:      map[string][]byte{},
		verified:   opts.Verified,
		verifyNote: opts.Note,
		started:    time.Now(),
	}
	if index, err := knowledge.Load(filepath.Join(opts.Root.Dir, "knowledge", "index.json")); err == nil {
		s.knowledge = index
	}
	for _, sample := range samples {
		crop, err := s.buildCrop(sample.ID)
		if err != nil {
			return nil, err
		}
		s.crops[sample.ID] = crop
	}
	return s, nil
}

// buildCrop renders the 224x224 model input of a sample as PNG.
func (s *Server) buildCrop(id string) ([]byte, error) {
	path, ok := s.root.SampleFile(id)
	if !ok {
		return nil, fmt.Errorf("unknown sample %s", id)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := vision.Decode(data)
	if err != nil {
		return nil, err
	}
	tensor := vision.Preprocess(img)
	plane := vision.InputSize * vision.InputSize
	out := image.NewRGBA(image.Rect(0, 0, vision.InputSize, vision.InputSize))
	for y := 0; y < vision.InputSize; y++ {
		for x := 0; x < vision.InputSize; x++ {
			o := y*out.Stride + x*4
			out.Pix[o] = tensor[y*vision.InputSize+x]
			out.Pix[o+1] = tensor[plane+y*vision.InputSize+x]
			out.Pix[o+2] = tensor[2*plane+y*vision.InputSize+x]
			out.Pix[o+3] = 255
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Handler returns the HTTP handler of the application.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/samples", s.handleSamples)
	mux.HandleFunc("/api/v1/samples/", s.handleSampleFile)
	mux.HandleFunc("/api/v1/status", s.handleStatus)
	mux.HandleFunc("/api/v1/config", s.handleConfig)
	mux.HandleFunc("/api/v1/infer", s.handleInfer)
	mux.HandleFunc("/api/v1/k230/connect", s.handleConnect)
	mux.HandleFunc("/api/v1/k230/disconnect", s.handleDisconnect)
	mux.HandleFunc("/api/v1/k230/stream", s.handleStream)
	mux.HandleFunc("/api/v1/k230/ports", s.handlePorts)
	mux.HandleFunc("/api/v1/agent/config", s.handleAgentConfig)
	mux.HandleFunc("/api/v1/agent/chat", s.handleAgentChat)
	mux.HandleFunc("/api/v1/agent/ask", s.handleAgentAsk)
	mux.HandleFunc("/", s.handleStatic)
	return s.withOriginCheck(mux)
}

// withOriginCheck rejects requests from other origins.
func (s *Server) withOriginCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			host := r.Host
			if !strings.Contains(origin, host) {
				writeError(w, http.StatusForbidden, "cross_origin_rejected", "只允许同源访问")
				return
			}
		}
		if r.Method != http.MethodOptions {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// writeJSON writes a JSON response.
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

// writeError writes the error shape of the contract.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"code": code, "message": message})
}

// handleSamples returns the three samples with their replay values.
func (s *Server) handleSamples(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 GET")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"samples": s.samples,
		"replay":  true,
		"note":    "数值为随包记录的样例回放，实际识别请使用实时识别窗口",
		"threshold": map[string]float64{
			"unhealthy": model.UnhealthyThreshold,
			"lesion":    model.LesionThreshold,
		},
	})
}

// handleSampleFile serves the whitelisted sample image and its model input.
func (s *Server) handleSampleFile(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/samples/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "not_found", "找不到该资源")
		return
	}
	id := parts[0]
	if _, ok := s.root.SampleFile(id); !ok {
		writeError(w, http.StatusNotFound, "not_found", "未知的样图编号")
		return
	}
	switch parts[1] {
	case "image":
		path, _ := s.root.SampleFile(id)
		data, err := os.ReadFile(path)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "sample_unavailable", "样图读取失败")
			return
		}
		w.Header().Set("Content-Type", contentType(path))
		w.Write(data)
	case "crop.png":
		crop, ok := s.crops[id]
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", "未知的样图编号")
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(crop)
	default:
		writeError(w, http.StatusNotFound, "not_found", "找不到该资源")
	}
}

// contentType guesses the media type of a file.
func contentType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	default:
		return "application/octet-stream"
	}
}

// statusModel describes one model file.
type statusModel struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	OK     bool   `json:"ok"`
}

// handleStatus reports the state of the application. It never touches the
// serial port.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 GET")
		return
	}
	models := map[string]statusModel{}
	for name, path := range map[string]string{
		"pc.health":   s.root.HealthModel(),
		"pc.symptoms": s.root.SymptomModel(),
	} {
		hash := fileHash(path)
		models[name] = statusModel{Path: path, SHA256: hash, OK: hash != ""}
	}
	runtimeInfo := map[string]any{"available": false}
	if s.runtime != nil {
		runtimeInfo = map[string]any{
			"available":  true,
			"version":    s.runtime.Version(),
			"apiVersion": s.runtime.APIVersion(),
			"dll":        s.runtime.DLLPath(),
			"dllSha256":  fileHash(s.runtime.DLLPath()),
		}
	}
	state := s.hub.State()
	writeJSON(w, http.StatusOK, map[string]any{
		"pc": map[string]any{
			"runtime":  runtimeInfo,
			"models":   models,
			"verified": s.verified,
			"note":     s.verifyNote,
		},
		"serial": map[string]any{
			"connected": s.hub.Connected(),
			"state":     state.State,
			"port":      state.Port,
			"detail":    state.Detail,
		},
		"board": map[string]any{
			"versionVerified": false,
			"imageWritten":    false,
			"note":            "板上版本未核验，本交接不向开发板写入任何文件",
		},
		"uptimeSeconds": int(time.Since(s.started).Seconds()),
	})
}

// handleConfig returns the thresholds and the label names.
func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	labels := map[string]string{}
	for _, label := range []string{"healthy", "wilt", "lesion", "unhealthy", "waiting", "reframe", "unavailable"} {
		labels[label] = assets.LabelName(label)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"threshold": map[string]float64{
			"unhealthy": model.UnhealthyThreshold,
			"lesion":    model.LesionThreshold,
		},
		"labels":    labels,
		"inputSize": vision.InputSize,
	})
}

// inferResult is the answer of one inference.
type inferResult struct {
	RequestID string   `json:"requestId"`
	Source    string   `json:"source"`
	Engine    string   `json:"engine"`
	Label     string   `json:"label"`
	LabelName string   `json:"labelName"`
	Unhealthy float64  `json:"unhealthy"`
	Lesion    *float64 `json:"lesion"`
	Healthy   float64  `json:"healthy"`
	Fresh     bool     `json:"fresh"`
	ElapsedMs float64  `json:"elapsedMs"`
	InputSHA  string   `json:"inputSha256"`
}

// handleInfer runs the PC cascade for an uploaded image or a sample.
func (s *Server) handleInfer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 POST")
		return
	}
	if s.cascade == nil {
		writeError(w, http.StatusServiceUnavailable, "model_unavailable", "模型不可用")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+1024)
	if err := r.ParseMultipartForm(MaxUploadBytes); err != nil {
		if strings.Contains(err.Error(), "too large") {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "上传内容超过 10 MiB")
			return
		}
		writeError(w, http.StatusBadRequest, "bad_request", "请求格式错误，需要 multipart/form-data")
		return
	}
	target := r.FormValue("target")
	if target == "" {
		target = "pc"
	}
	if target == "k230" {
		writeError(w, http.StatusConflict, "target_not_supported", "板端没有上传静态图的推理协议，请改用板载镜头")
		return
	}
	if target != "pc" {
		writeError(w, http.StatusBadRequest, "bad_target", "target 只支持 pc")
		return
	}
	requestID := r.FormValue("requestId")
	sampleID := r.FormValue("sampleId")
	_, fileHeader, err := r.FormFile("file")
	if err != nil && sampleID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "需要 file 或 sampleId")
		return
	}

	var (
		data   []byte
		source string
	)
	switch {
	case sampleID != "":
		path, ok := s.root.SampleFile(sampleID)
		if !ok {
			writeError(w, http.StatusNotFound, "unknown_sample", "未知的样图编号")
			return
		}
		data, err = os.ReadFile(path)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "sample_unavailable", "样图读取失败")
			return
		}
		source = "sample"
	default:
		if fileHeader.Size > MaxUploadBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "上传内容超过 10 MiB")
			return
		}
		data, err = readLimited(fileHeader, MaxUploadBytes)
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "上传内容超过 10 MiB")
			return
		}
		source = "image"
	}

	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, "bad_image", "图片内容为空")
		return
	}
	// The pixel count is limited before the image is decoded.
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_image", "图片损坏或格式不支持")
		return
	}
	if format != "jpeg" && format != "png" {
		writeError(w, http.StatusBadRequest, "bad_image", "只支持 JPEG 和 PNG 图片")
		return
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxImagePixels {
		writeError(w, http.StatusRequestEntityTooLarge, "image_too_large", "图片像素总量超过限制")
		return
	}
	img, err := vision.Decode(data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_image", "图片损坏或格式不支持")
		return
	}
	tensor := vision.Preprocess(img)
	started := time.Now()
	result, err := s.cascade.Infer(tensor)
	if err != nil {
		log.Printf("inference failed: %v", err)
		writeError(w, http.StatusServiceUnavailable, "inference_failed", "推理失败")
		return
	}
	writeJSON(w, http.StatusOK, inferResult{
		RequestID: requestID,
		Source:    source,
		Engine:    result.Engine,
		Label:     result.Label,
		LabelName: assets.LabelName(result.Label),
		Unhealthy: result.Unhealthy,
		Lesion:    result.Lesion,
		Healthy:   result.HealthScore,
		Fresh:     true,
		ElapsedMs: float64(time.Since(started).Microseconds()) / 1000,
		InputSHA:  vision.SHA256Hex(tensor),
	})
}

// readLimited reads at most limit bytes from an uploaded file.
func readLimited(fh *multipart.FileHeader, limit int64) ([]byte, error) {
	file, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit+1))
}

// connectRequest is the body of POST /api/v1/k230/connect.
type connectRequest struct {
	Port string `json:"port"`
	Mode string `json:"mode"`
}

// handleConnect attaches to the board or starts the packaged RAM script.
func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 POST")
		return
	}
	var req connectRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil && err != io.EOF {
		writeError(w, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if req.Port == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "缺少 port")
		return
	}
	switch req.Mode {
	case "", "attach":
		if err := s.hub.Attach(req.Port); err != nil {
			if strings.Contains(err.Error(), "busy") {
				writeError(w, http.StatusConflict, "board_busy", err.Error())
				return
			}
			writeError(w, http.StatusBadGateway, "connect_failed", err.Error())
			return
		}
	case "start":
		script, err := os.ReadFile(s.root.BoardScript())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "script_missing", "随包脚本不可用")
			return
		}
		if err := s.hub.Start(req.Port, script); err != nil {
			if strings.Contains(err.Error(), "busy") {
				writeError(w, http.StatusConflict, "board_busy", err.Error())
				return
			}
			writeError(w, http.StatusBadGateway, "connect_failed", err.Error())
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "bad_mode", "mode 只支持 attach 或 start")
		return
	}
	writeJSON(w, http.StatusOK, s.hub.State())
}

// handleDisconnect releases the board connection.
func (s *Server) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 POST")
		return
	}
	if err := s.hub.Disconnect(); err != nil {
		writeError(w, http.StatusInternalServerError, "disconnect_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.hub.State())
}

// handleStream distributes the board events as server sent events.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 GET")
		return
	}
	if !s.hub.Connected() {
		writeError(w, http.StatusConflict, "not_connected", "开发板未连接")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "stream_unsupported", "当前环境不支持流式响应")
		return
	}
	events, cancel := s.hub.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	state := s.hub.State()
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", board.EventStatus, mustJSON(state))
	flusher.Flush()
	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		case event, ok := <-events:
			if !ok {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Name, event.Data)
			flusher.Flush()
		}
	}
}

// handlePorts lists the detected boards without opening a port.
func (s *Server) handlePorts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 GET")
		return
	}
	devices, err := board.ListDevices()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"devices": []board.Device{}, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

// handleStatic serves the built frontend and falls back to index.html so
// that /demo and /live can be opened directly.
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "只支持 GET")
		return
	}
	if s.webDir == "" {
		writeError(w, http.StatusNotFound, "not_found", "前端未构建")
		return
	}
	clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	if clean == "." || clean == "/" {
		clean = "index.html"
	}
	target := filepath.Join(s.webDir, filepath.FromSlash(clean))
	if info, err := os.Stat(target); err != nil || info.IsDir() {
		target = filepath.Join(s.webDir, "index.html")
	}
	data, err := os.ReadFile(target)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "找不到该资源")
		return
	}
	switch {
	case strings.HasSuffix(target, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case strings.HasSuffix(target, ".js"):
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case strings.HasSuffix(target, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(target, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	case strings.HasSuffix(target, ".json"):
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.Write(data)
}

// mustJSON encodes a value that cannot fail.
func mustJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(data)
}

// fileHash returns the lower case hex SHA-256 of a file or an empty string.
func fileHash(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return vision.SHA256Hex(data)
}

// ParsePortNumber is a helper for the tests.
func ParsePortNumber(text string) (int, error) {
	return strconv.Atoi(text)
}
