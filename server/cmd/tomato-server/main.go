// Command tomato-server serves the local application: the API under /api/v1
// and the built frontend from the same origin.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"tomato.local/server/internal/api"
	"tomato.local/server/internal/assets"
	"tomato.local/server/internal/model"
	"tomato.local/server/internal/ort"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "监听地址，只接受本机访问")
	root := flag.String("root", "", "运行资源目录，包含 models、samples 和 reference")
	web := flag.String("web", "", "前端构建目录")
	dll := flag.String("dll", "", "onnxruntime.dll 的路径")
	threads := flag.Int("threads", 4, "ONNX Runtime 线程数")
	flag.Parse()

	base := executableDir()
	if *root == "" {
		*root = filepath.Join(base, "runtime")
	}
	if *web == "" {
		*web = filepath.Join(base, "web")
	}
	if *dll == "" {
		*dll = filepath.Join(base, "onnxruntime.dll")
	}

	log.SetFlags(log.Ltime)
	assetsRoot := assets.New(*root)

	runtime, err := ort.Open(*dll)
	if err != nil {
		log.Fatalf("无法加载 ONNX Runtime: %v", err)
	}
	log.Printf("ONNX Runtime %s 已从 %s 加载 (C API v%d)", runtime.Version(), runtime.DLLPath(), runtime.APIVersion())

	cascade, err := model.Load(runtime, model.Options{
		HealthModel:  assetsRoot.HealthModel(),
		SymptomModel: assetsRoot.SymptomModel(),
		Threads:      *threads,
	})
	if err != nil {
		log.Fatalf("无法加载模型: %v", err)
	}
	defer cascade.Close()

	verified, note := verifyRuntime(assetsRoot, cascade)
	if verified {
		log.Printf("模型自检通过: %s", note)
	} else {
		log.Printf("模型自检未通过: %s", note)
	}

	server, err := api.New(api.Options{
		Root:     assetsRoot,
		Cascade:  cascade,
		Runtime:  runtime,
		WebDir:   *web,
		Verified: verified,
		Note:     note,
	})
	if err != nil {
		log.Fatalf("无法准备应用: %v", err)
	}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("演示窗口  http://%s/demo", *addr)
		log.Printf("实时识别  http://%s/live", *addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("服务启动失败: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Println("正在关闭服务")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

// verifyRuntime feeds the recorded reference tensor into the runtime and
// compares the scores with the recorded values.
func verifyRuntime(root assets.Root, cascade *model.Cascade) (bool, string) {
	samples, err := root.LoadSamples()
	if err != nil {
		return false, "无法读取参考记录: " + err.Error()
	}
	tensorPath := filepath.Join(root.Dir, "reference", "tensors", "healthy.bin")
	data, err := os.ReadFile(tensorPath)
	if err != nil {
		return false, "参考张量缺失: " + err.Error()
	}
	result, err := cascade.Infer(data)
	if err != nil {
		return false, "自检推理失败: " + err.Error()
	}
	for _, sample := range samples {
		if sample.ID != "healthy" {
			continue
		}
		diff := result.Unhealthy - sample.Unhealthy
		if diff < 0 {
			diff = -diff
		}
		if diff > 1e-5 {
			return false, fmt.Sprintf("健康样例分数偏差 %.3g 超过 1e-5", diff)
		}
		return true, fmt.Sprintf("健康样例 p=%.10f 与记录一致", result.Unhealthy)
	}
	return false, "参考记录缺少健康样例"
}

// executableDir returns the directory of the running program.
func executableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}
