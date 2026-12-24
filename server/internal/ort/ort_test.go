package ort

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"
)

// runtimeFiles resolves the runtime and the model for the binding test.
func runtimeFiles(t *testing.T) (string, string) {
	t.Helper()
	dll := os.Getenv("TOMATO_ORT_DLL")
	if dll == "" {
		dll = filepath.Join("..", "..", "..", "runtime", "onnxruntime.dll")
	}
	model := os.Getenv("TOMATO_ORT_MODEL")
	if model == "" {
		model = filepath.Join("..", "..", "..", "runtime", "models", "pc", "tomato.onnx")
	}
	if _, err := os.Stat(dll); err != nil {
		t.Skip("the onnx runtime is not available, set TOMATO_ORT_DLL")
	}
	if _, err := os.Stat(model); err != nil {
		t.Skip("the model is not available, set TOMATO_ORT_MODEL")
	}
	return dll, model
}

// TestBindingKeepsOutParameters runs the binding in a fresh goroutine
// every time. A new goroutine starts with a small stack that grows during
// the first call. A buffer that lives on the stack would then keep its old
// value, and the runtime would report an empty tensor.
func TestBindingKeepsOutParameters(t *testing.T) {
	dll, model := runtimeFiles(t)
	rt, err := Open(dll)
	if err != nil {
		t.Fatal(err)
	}
	env, err := rt.NewEnv(LogLevelWarning, "ort-test")
	if err != nil {
		t.Fatal(err)
	}
	defer env.Close()
	opts, err := env.NewSessionOptions()
	if err != nil {
		t.Fatal(err)
	}
	defer opts.Close()
	session, err := env.NewSession(model, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	data := make([]float32, 3*224*224)
	for i := range data {
		data[i] = float32(i % 255)
	}
	shape := []int64{1, 3, 224, 224}

	for i := 0; i < 100; i++ {
		out, err := func() ([]float32, error) {
			// A fresh goroutine has a fresh stack.
			ch := make(chan struct {
				values []float32
				err    error
			}, 1)
			go func() {
				values, err := session.RunFloat32("rgb", shape, data, "logits")
				ch <- struct {
					values []float32
					err    error
				}{values, err}
			}()
			result := <-ch
			return result.values, result.err
		}()
		if err != nil {
			t.Fatalf("run %d failed: %v", i, err)
		}
		if len(out) != 2 {
			t.Fatalf("run %d returned %d values", i, len(out))
		}
	}
}

// TestCreateTensorRejectsEmptyData checks the argument handling of the
// tensor creation.
func TestCreateTensorRejectsEmptyData(t *testing.T) {
	dll, model := runtimeFiles(t)
	rt, err := Open(dll)
	if err != nil {
		t.Fatal(err)
	}
	env, err := rt.NewEnv(LogLevelWarning, "ort-test")
	if err != nil {
		t.Fatal(err)
	}
	defer env.Close()
	opts, err := env.NewSessionOptions()
	if err != nil {
		t.Fatal(err)
	}
	defer opts.Close()
	session, err := env.NewSession(model, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	buf := newSlots()
	shape := []int64{1, 3, 224, 224}
	buf.i64 = append(buf.i64, shape...)
	data := make([]float32, 1)
	ptr, err := rt.call("CreateTensorWithDataAsOrtValue", session.mem,
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*4),
		uintptr(unsafe.Pointer(&buf.i64[0])), uintptr(len(buf.i64)), 1,
		uintptr(unsafe.Pointer(&buf.ptr)))
	if err != nil {
		t.Fatal(err)
	}
	// The length does not match the shape, the runtime has to report it.
	if e := rt.status(ptr); e == nil {
		t.Fatal("a wrong tensor size must be rejected")
	}
}
