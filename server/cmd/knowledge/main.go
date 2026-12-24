// Command knowledge builds the offline index of the project material.
//
// The source folder is only read. The index is written to the runtime
// directory, where the server loads it at startup.
package main

import (
	"archive/zip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"tomato.local/server/internal/knowledge"
)

var (
	sourceDir = flag.String("src", "", "folder with the project material, read only")
	outFile   = flag.String("out", "", "file that receives the index")
	extraList = flag.String("extra", "", "comma separated files added to the corpus")
	maxBytes  = flag.Int64("max-bytes", 512*1024, "largest indexed file")
)

var skippedFolders = map[string]bool{
	".venv": true, ".uv-cache": true, "node_modules": true, ".git": true,
	"__pycache__": true, "gmodel_dump_dir": true, "images": true,
	"tensors": true, "compiler": true, ".idea": true,
}

var textExtensions = map[string]bool{
	".md": true, ".txt": true, ".py": true, ".json": true, ".csv": true,
	".html": true, ".htm": true, ".log": true, ".yml": true, ".yaml": true,
	".in": true, ".docx": true,
}

func main() {
	flag.Parse()
	if *sourceDir == "" || *outFile == "" {
		fmt.Fprintln(os.Stderr, "usage: knowledge -src <folder> -out <file> [-extra <files>]")
		os.Exit(2)
	}
	index := &knowledge.Index{
		Version: 1,
		BuiltAt: time.Now().Format(time.RFC3339),
		Source:  *sourceDir,
	}
	files := map[string]bool{}
	err := filepath.WalkDir(*sourceDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != *sourceDir && skippedFolders[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !textExtensions[strings.ToLower(filepath.Ext(entry.Name()))] {
			return nil
		}
		info, statErr := entry.Info()
		if statErr != nil || info.Size() > *maxBytes {
			return nil
		}
		relative, relErr := filepath.Rel(*sourceDir, path)
		if relErr != nil {
			return nil
		}
		chunks, chunkErr := readChunks(filepath.ToSlash(relative), path)
		if chunkErr != nil {
			return nil
		}
		if len(chunks) > 0 {
			files[relative] = true
			index.Chunks = append(index.Chunks, chunks...)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "walk failed:", err)
		os.Exit(1)
	}
	for _, extra := range strings.Split(*extraList, ",") {
		extra = strings.TrimSpace(extra)
		if extra == "" {
			continue
		}
		name := "sources/" + filepath.Base(extra)
		chunks, chunkErr := readChunks(name, extra)
		if chunkErr != nil {
			fmt.Fprintln(os.Stderr, "extra file skipped:", extra, chunkErr)
			continue
		}
		files[name] = true
		index.Chunks = append(index.Chunks, chunks...)
	}
	index.Files = len(files)
	for i := range index.Chunks {
		index.Chunks[i].ID = i
	}
	raw, err := json.Marshal(index)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot encode the index:", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(*outFile), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "cannot create the output folder:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outFile, raw, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "cannot write the index:", err)
		os.Exit(1)
	}
	fmt.Printf("files=%d chunks=%d bytes=%d -> %s\n", index.Files, len(index.Chunks), len(raw), *outFile)
}

// readChunks extracts the text of one file and splits it into passages.
func readChunks(name, path string) ([]knowledge.Chunk, error) {
	text, err := extract(path)
	if err != nil {
		return nil, err
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	kind := kindOf(path)
	title := filepath.Base(path)
	chunks := make([]knowledge.Chunk, 0, 8)
	const (
		maxChars = 1400
		maxLines = 40
		overlap  = 6
	)
	buffer := make([]string, 0, maxLines)
	start := 0
	flush := func(end int) {
		body := strings.TrimSpace(strings.Join(buffer, "\n"))
		if len(body) >= 40 {
			chunks = append(chunks, knowledge.Chunk{
				Path: name, Title: title, Kind: kind,
				Start: start + 1, End: end + 1, Text: body,
			})
		}
		buffer = buffer[:0]
	}
	size := 0
	for i := 0; i < len(lines); {
		if len(buffer) == 0 {
			start = i
		}
		buffer = append(buffer, lines[i])
		size += len(lines[i]) + 1
		i++
		if size < maxChars && len(buffer) < maxLines {
			continue
		}
		flush(i - 1)
		size = 0
		keep := overlap
		if keep > len(lines)-i {
			keep = len(lines) - i
		}
		if keep > 0 {
			buffer = append(buffer[:0], lines[i:i+keep]...)
			start = i
			i += keep
		}
	}
	if len(buffer) > 0 {
		flush(len(lines) - 1)
	}
	return chunks, nil
}

// kindOf maps the file extension to a readable kind.
func kindOf(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".py":
		return "code"
	case ".md", ".docx", ".html", ".htm":
		return "doc"
	case ".json", ".csv":
		return "data"
	case ".log", ".txt":
		return "log"
	default:
		return "text"
	}
}

var (
	scriptPattern = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	stylePattern  = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	tagPattern    = regexp.MustCompile(`(?s)<[^>]*>`)
	paraPattern   = regexp.MustCompile(`(?i)</w:p>`)
)

// extract returns the readable text of a file.
func extract(path string) (string, error) {
	if strings.EqualFold(filepath.Ext(path), ".docx") {
		return docxText(path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	text := strings.TrimPrefix(string(raw), "\ufeff")
	if strings.EqualFold(filepath.Ext(path), ".html") || strings.EqualFold(filepath.Ext(path), ".htm") {
		text = stripHTML(text)
	}
	return text, nil
}

// docxText reads the main document of a Word file.
func docxText(path string) (string, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.Name != "word/document.xml" {
			continue
		}
		handle, openErr := file.Open()
		if openErr != nil {
			return "", openErr
		}
		defer handle.Close()
		raw, readErr := io.ReadAll(handle)
		if readErr != nil {
			return "", readErr
		}
		text := paraPattern.ReplaceAllString(string(raw), "\n")
		text = stripHTML(text)
		return text, nil
	}
	return "", fmt.Errorf("no document part")
}

// stripHTML removes the markup and decodes the common entities.
func stripHTML(text string) string {
	text = scriptPattern.ReplaceAllString(text, " ")
	text = stylePattern.ReplaceAllString(text, " ")
	text = tagPattern.ReplaceAllString(text, " ")
	replacer := strings.NewReplacer(
		"&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">",
		"&quot;", "\"", "&apos;", "'", "&#39;", "'", "&mdash;", "-",
	)
	text = replacer.Replace(text)
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = strings.Join(strings.Fields(lines[i]), " ")
	}
	return strings.Join(lines, "\n")
}

// sortedNames is used by the tests to compare the file list.
func sortedNames(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for name := range values {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
