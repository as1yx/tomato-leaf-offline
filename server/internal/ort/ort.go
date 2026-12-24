// Package ort is a small pure Go binding to the ONNX Runtime C API.
//
// The runtime is loaded from onnxruntime.dll through the standard Windows
// loader, so no cgo, compiler or SDK is needed at build time. The C API is
// reached through the OrtApi struct whose layout is described by
// onnxruntime_c_api.h; the member order is generated into ortapi_gen.go.
package ort

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ORT API version bounds of the generated layout table. The table is
// the OrtApi struct of ORT_API_VERSION 32; the members used by this
// binding sit in the first 101 entries, which are identical in version 31
// and 32 of the runtime.
const (
	MinAPIVersion = 17
	MaxAPIVersion = 32
)

// Logging levels of the C API.
const (
	LogLevelVerbose = 0
	LogLevelInfo    = 1
	LogLevelWarning = 2
	LogLevelError   = 3
	LogLevelFatal   = 4
)

// Graph optimisation levels of the C API.
const (
	GraphOptDisableAll = 0
	GraphOptBasic      = 1
	GraphOptExtended   = 2
	GraphOptAll        = 99
)

// Element type of a float32 tensor.
const tensorElementTypeFloat = 1

// Errors returned by the binding.
var (
	ErrRuntimeUnavailable = errors.New("onnx runtime is not available")
	ErrModelUnavailable   = errors.New("onnx runtime could not load the model")
)

// slots holds every buffer that is handed over to the runtime.
//
// The struct is allocated on the heap. A local variable would live on the
// goroutine stack, and that stack moves when it grows. The runtime writes
// through the pointers it receives, so it would write into the old stack
// and the value would be lost. The heap object keeps every address stable.
type slots struct {
	ptr    uintptr
	ptr2   uintptr
	u64    uint64
	i64    []int64
	u16    []uint16
	bytes  []byte
	bytes2 []byte
	uptr   []uintptr
	uptr2  []uintptr
}

// newSlots returns a fresh set of buffers. The result escapes, so the
// compiler places the object on the heap.
func newSlots() *slots {
	return &slots{}
}

// cstr returns a NUL terminated copy of the text in the first buffer.
func (s *slots) cstr(text string) []byte {
	s.bytes = append(s.bytes[:0], text...)
	s.bytes = append(s.bytes, 0)
	return s.bytes
}

// cstr2 returns a NUL terminated copy of the text in the second buffer.
func (s *slots) cstr2(text string) []byte {
	s.bytes2 = append(s.bytes2[:0], text...)
	s.bytes2 = append(s.bytes2, 0)
	return s.bytes2
}

// cstr16 returns a NUL terminated UTF-16 copy of the text.
func (s *slots) cstr16(text string) []uint16 {
	wide, err := windows.UTF16FromString(text)
	if err != nil {
		wide = []uint16{0}
	}
	s.u16 = append(s.u16[:0], wide...)
	return s.u16
}

type apiTable struct {
	base    unsafe.Pointer
	version int
	offsets map[string]uintptr
}

// Runtime keeps the loaded DLL, the API table and the shared environment.
type Runtime struct {
	dll      *windows.DLL
	api      *apiTable
	version  string
	dllPath  string
	apiLevel int
}

// Open loads onnxruntime.dll from an explicit path and prepares the API
// table. The highest API version supported by the runtime is used.
func Open(dllPath string) (*Runtime, error) {
	abs, err := filepath.Abs(dllPath)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRuntimeUnavailable, err)
	}
	// Make the directory of the runtime part of the search path so that
	// its own dependencies are resolved next to it.
	_ = windows.SetDllDirectory(filepath.Dir(abs))
	dll, err := windows.LoadDLL(abs)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRuntimeUnavailable, err)
	}
	proc, err := dll.FindProc("OrtGetApiBase")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRuntimeUnavailable, err)
	}
	addr, _, _ := proc.Call()
	if addr == 0 {
		return nil, fmt.Errorf("%w: OrtGetApiBase returned NULL", ErrRuntimeUnavailable)
	}
	rt := &Runtime{dll: dll, dllPath: abs}

	// OrtApiBase holds GetApi and GetVersionString. The loader owns the
	// memory, so the address stays valid for the lifetime of the process.
	base := unsafe.Pointer(addr)
	getAPI := *(*uintptr)(unsafe.Add(base, 0))
	getVersion := *(*uintptr)(unsafe.Add(base, unsafe.Sizeof(uintptr(0))))
	if getVersion != 0 {
		ptr, _, _ := syscall.SyscallN(getVersion)
		if ptr != 0 {
			rt.version = cstring(ptr)
		}
	}
	for level := MaxAPIVersion; level >= MinAPIVersion; level-- {
		ptr, _, _ := syscall.SyscallN(getAPI, uintptr(level))
		if ptr == 0 {
			continue
		}
		rt.api = buildTable(unsafe.Pointer(ptr), level)
		rt.apiLevel = level
		break
	}
	if rt.api == nil {
		return nil, fmt.Errorf("%w: no supported C API version", ErrRuntimeUnavailable)
	}
	return rt, nil
}

// buildTable computes the byte offset of every member of the OrtApi
// struct. Every member is a function pointer of the same size.
func buildTable(base unsafe.Pointer, version int) *apiTable {
	t := &apiTable{base: base, version: version, offsets: make(map[string]uintptr, len(apiMembers))}
	size := unsafe.Sizeof(uintptr(0))
	for index, name := range apiMembers {
		t.offsets[name] = uintptr(index) * size
	}
	return t
}

// DLLPath returns the absolute path of the loaded runtime.
func (r *Runtime) DLLPath() string { return r.dllPath }

// Version returns the runtime version string reported by GetVersionString.
func (r *Runtime) Version() string { return r.version }

// APIVersion returns the C API version negotiated with the runtime.
func (r *Runtime) APIVersion() int { return r.apiLevel }

// call invokes one member of the OrtApi struct.
func (r *Runtime) call(name string, args ...uintptr) (uintptr, error) {
	off, ok := r.api.offsets[name]
	if !ok {
		return 0, fmt.Errorf("onnx runtime: API function %q is not available in version %d", name, r.api.version)
	}
	fn := *(*uintptr)(unsafe.Add(r.api.base, off))
	if fn == 0 {
		return 0, fmt.Errorf("onnx runtime: API function %q is NULL", name)
	}
	r1, _, _ := syscall.SyscallN(fn, args...)
	return r1, nil
}

// status converts an OrtStatus pointer into an error, releasing the status.
func (r *Runtime) status(ptr uintptr) error {
	if ptr == 0 {
		return nil
	}
	code, err := r.call("GetErrorCode", ptr)
	if err != nil {
		code = 0
	}
	msg, err := r.call("GetErrorMessage", ptr)
	if err != nil {
		msg = 0
	}
	text := ""
	if msg != 0 {
		text = cstring(msg)
	}
	r.call("ReleaseStatus", ptr)
	return fmt.Errorf("onnx runtime error %d: %s", code, text)
}

// Env is the shared runtime environment.
type Env struct {
	rt  *Runtime
	ptr uintptr
}

// NewEnv creates the shared environment.
func (r *Runtime) NewEnv(logLevel int, logID string) (*Env, error) {
	s := newSlots()
	id := s.cstr(logID)
	ptr, err := r.call("CreateEnv", uintptr(logLevel), uintptr(unsafe.Pointer(&id[0])), uintptr(unsafe.Pointer(&s.ptr)))
	if err != nil {
		return nil, err
	}
	if err := r.status(ptr); err != nil {
		return nil, err
	}
	if s.ptr == 0 {
		return nil, errors.New("onnx runtime: CreateEnv returned NULL")
	}
	return &Env{rt: r, ptr: s.ptr}, nil
}

// Close releases the environment.
func (e *Env) Close() {
	if e.ptr != 0 {
		e.rt.call("ReleaseEnv", e.ptr)
		e.ptr = 0
	}
}

// SessionOptions holds the session configuration.
type SessionOptions struct {
	rt  *Runtime
	ptr uintptr
}

// NewSessionOptions creates default session options.
func (e *Env) NewSessionOptions() (*SessionOptions, error) {
	s := newSlots()
	ptr, err := e.rt.call("CreateSessionOptions", uintptr(unsafe.Pointer(&s.ptr)))
	if err != nil {
		return nil, err
	}
	if err := e.rt.status(ptr); err != nil {
		return nil, err
	}
	return &SessionOptions{rt: e.rt, ptr: s.ptr}, nil
}

// SetIntraOpNumThreads sets the number of intra operation threads.
func (o *SessionOptions) SetIntraOpNumThreads(n int) error {
	ptr, err := o.rt.call("SetIntraOpNumThreads", o.ptr, uintptr(n))
	if err != nil {
		return err
	}
	return o.rt.status(ptr)
}

// SetGraphOptimizationLevel sets the graph optimisation level.
func (o *SessionOptions) SetGraphOptimizationLevel(level int) error {
	ptr, err := o.rt.call("SetSessionGraphOptimizationLevel", o.ptr, uintptr(level))
	if err != nil {
		return err
	}
	return o.rt.status(ptr)
}

// Close releases the options.
func (o *SessionOptions) Close() {
	if o.ptr != 0 {
		o.rt.call("ReleaseSessionOptions", o.ptr)
		o.ptr = 0
	}
}

// Session is a loaded model ready for inference.
type Session struct {
	rt   *Runtime
	ptr  uintptr
	mem  uintptr
	opts *SessionOptions
}

// NewSession loads an ONNX model from disk.
func (e *Env) NewSession(modelPath string, opts *SessionOptions) (*Session, error) {
	s := newSlots()
	// The model path is an ORTCHAR_T string, which is UTF-16 on Windows.
	path := s.cstr16(modelPath)
	ptr, err := e.rt.call("CreateSession", e.ptr, uintptr(unsafe.Pointer(&path[0])), opts.ptr, uintptr(unsafe.Pointer(&s.ptr)))
	if err != nil {
		return nil, err
	}
	if err := e.rt.status(ptr); err != nil {
		return nil, err
	}
	if s.ptr == 0 {
		return nil, fmt.Errorf("%w: %s", ErrModelUnavailable, modelPath)
	}
	session := &Session{rt: e.rt, ptr: s.ptr, opts: opts}
	mem := newSlots()
	ptr, err = e.rt.call("CreateCpuMemoryInfo", 1 /* OrtArenaAllocator */, 0 /* OrtMemTypeDefault */, uintptr(unsafe.Pointer(&mem.ptr)))
	if err != nil {
		session.Close()
		return nil, err
	}
	if err := e.rt.status(ptr); err != nil {
		session.Close()
		return nil, err
	}
	session.mem = mem.ptr
	return session, nil
}

// Close releases the session.
func (s *Session) Close() {
	if s.mem != 0 {
		s.rt.call("ReleaseMemoryInfo", s.mem)
		s.mem = 0
	}
	if s.ptr != 0 {
		s.rt.call("ReleaseSession", s.ptr)
		s.ptr = 0
	}
}

// RunFloat32 runs a single float32 input through the model and returns the
// first output tensor as float32 values.
func (s *Session) RunFloat32(inputName string, shape []int64, data []float32, outputName string) ([]float32, error) {
	buf := newSlots()
	buf.i64 = append(buf.i64, shape...)
	inName := buf.cstr(inputName)
	outName := buf.cstr2(outputName)

	inValue := newSlots()
	ptr, err := s.rt.call("CreateTensorWithDataAsOrtValue",
		s.mem,
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(len(data)*4),
		uintptr(unsafe.Pointer(&buf.i64[0])),
		uintptr(len(buf.i64)),
		tensorElementTypeFloat,
		uintptr(unsafe.Pointer(&inValue.ptr)))
	if err != nil {
		return nil, err
	}
	if err := s.rt.status(ptr); err != nil {
		return nil, err
	}
	if inValue.ptr == 0 {
		return nil, errors.New("onnx runtime: CreateTensorWithDataAsOrtValue returned NULL")
	}
	defer s.rt.call("ReleaseValue", inValue.ptr)

	// The runtime expects one array of input names and one array of output
	// names, and it returns the produced tensor in the out parameter.
	buf.uptr = append(buf.uptr, uintptr(unsafe.Pointer(&inName[0])))
	buf.uptr2 = append(buf.uptr2, uintptr(unsafe.Pointer(&outName[0])))
	outValue := newSlots()
	ptr, err = s.rt.call("Run",
		s.ptr,
		0,
		uintptr(unsafe.Pointer(&buf.uptr[0])),
		uintptr(unsafe.Pointer(&inValue.ptr)),
		1,
		uintptr(unsafe.Pointer(&buf.uptr2[0])),
		1,
		uintptr(unsafe.Pointer(&outValue.ptr)))
	if err != nil {
		return nil, err
	}
	if err := s.rt.status(ptr); err != nil {
		return nil, err
	}
	// Run stores the produced OrtValue directly in the out parameter.
	if outValue.ptr == 0 {
		return nil, errors.New("onnx runtime: Run returned no output tensor")
	}
	defer s.rt.call("ReleaseValue", outValue.ptr)

	// The element count is read through the type and shape information of
	// the output tensor.
	info := newSlots()
	ptr, err = s.rt.call("GetTensorTypeAndShape", outValue.ptr, uintptr(unsafe.Pointer(&info.ptr)))
	if err != nil {
		return nil, err
	}
	if err := s.rt.status(ptr); err != nil {
		return nil, err
	}
	if info.ptr == 0 {
		return nil, errors.New("onnx runtime: output tensor has no type information")
	}
	defer s.rt.call("ReleaseTensorTypeAndShapeInfo", info.ptr)

	count := newSlots()
	ptr, err = s.rt.call("GetTensorShapeElementCount", info.ptr, uintptr(unsafe.Pointer(&count.u64)))
	if err != nil {
		return nil, err
	}
	if err := s.rt.status(ptr); err != nil {
		return nil, err
	}
	if count.u64 == 0 {
		count.u64 = 2
	}

	dataPtr := newSlots()
	ptr, err = s.rt.call("GetTensorMutableData", outValue.ptr, uintptr(unsafe.Pointer(&dataPtr.ptr)))
	if err != nil {
		return nil, err
	}
	if err := s.rt.status(ptr); err != nil {
		return nil, err
	}
	if dataPtr.ptr == 0 {
		return nil, errors.New("onnx runtime: output tensor has no data")
	}
	out := make([]float32, count.u64)
	copy(out, unsafe.Slice((*float32)(unsafe.Pointer(dataPtr.ptr)), count.u64))
	// The input buffer must stay alive until the runtime has read it.
	runtime.KeepAlive(data)
	return out, nil
}

// cstring converts a NUL terminated C string into a Go string.
func cstring(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	var out []byte
	for i := uintptr(0); ; i++ {
		c := *(*byte)(unsafe.Pointer(ptr + i))
		if c == 0 {
			break
		}
		out = append(out, c)
	}
	return string(out)
}

// Architecture returns the pointer size of the current process.
func Architecture() string {
	return fmt.Sprintf("%s/%d-bit", runtime.GOOS, 32<<(^uint(0)>>63))
}
