// Command recorder collects the acceptance artefacts of the 3D demonstration.
// It is a development helper and is not part of the delivered application.
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("usage: recorder <addr> <output dir>")
		os.Exit(1)
	}
	addr := os.Args[1]
	dir := os.Args[2]
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	http.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		name := r.URL.Query().Get("name")
		if name == "" {
			name = "artifact.bin"
		}
		name = filepath.Base(strings.ReplaceAll(name, "\\", "_"))
		path := filepath.Join(dir, name)
		file, err := os.Create(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer file.Close()
		written, err := io.Copy(file, r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		fmt.Printf("saved %s (%d bytes)\n", path, written)
		fmt.Fprintf(w, "{\"saved\":%q,\"bytes\":%d}", path, written)
	})
	// A small page that reports what has been collected.
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		entries, _ := os.ReadDir(dir)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		for _, entry := range entries {
			info, _ := entry.Info()
			fmt.Fprintf(w, "%s %d\n", entry.Name(), info.Size())
		}
	})
	fmt.Println("recorder listening on", addr, "writing to", dir)
	if err := http.ListenAndServe(addr, nil); err != nil {
		panic(err)
	}
}
