package knowledge

import (
	"strings"
	"testing"
)

func TestTokenizeKeepsWordsAndChinesePairs(t *testing.T) {
	tokens := Tokenize("MobileNetV2 量化 threshold")
	found := map[string]bool{}
	for _, token := range tokens {
		found[token] = true
	}
	if !found["mobilenetv2"] {
		t.Fatal("the latin word must survive the tokenizer")
	}
	if !found["量化"] {
		t.Fatal("the chinese pair must survive the tokenizer")
	}
	if !found["量"] {
		t.Fatal("the chinese character must survive the tokenizer")
	}
}

func TestSearchFindsTheBestPassage(t *testing.T) {
	index := &Index{Chunks: []Chunk{
		{Path: "board/pair_guard.py", Text: "GATE = 0.38 是一级异常阈值，LESION = 0.50 是二级病变阈值。"},
		{Path: "readme.md", Text: "项目训练 MobileNetV2 识别番茄叶片。"},
	}}
	index.prepare()
	hits := index.Search("级联阈值 0.38", 2)
	if len(hits) == 0 {
		t.Fatal("the query must match at least one passage")
	}
	if hits[0].Chunk.Path != "board/pair_guard.py" {
		t.Fatalf("unexpected best passage: %s", hits[0].Chunk.Path)
	}
}

func TestSearchPrefersTheNamedFile(t *testing.T) {
	index := &Index{Chunks: []Chunk{
		{Path: "board/pair_guard.py", Text: "GATE = 0.38"},
		{Path: "docs/notes.md", Text: "pair_guard 里记录了 GATE 与 LESION 的取值，板端与电脑端共用。"},
	}}
	index.prepare()
	hits := index.Search("pair_guard 里的 GATE 是多少", 2)
	if len(hits) == 0 {
		t.Fatal("the query must match at least one passage")
	}
	if hits[0].Chunk.Path != "board/pair_guard.py" {
		t.Fatalf("the named file must win: %s", hits[0].Chunk.Path)
	}
}

func TestFocusPicksTheRelevantLines(t *testing.T) {
	index := &Index{Chunks: []Chunk{
		{
			Path: "task.docx", Start: 1, Kind: "doc",
			Text: "接口约定\nGET /samples 只返回三个固定 ID\n前端仅用 React 19、TypeScript、Vite 和原生 CSS\nGo 优先用标准库",
		},
	}}
	index.prepare()
	hits := index.Search("前端用什么技术", 1)
	lines := index.Focus("前端用什么技术", hits, 2)
	if len(lines) == 0 {
		t.Fatal("the focus must return at least one line")
	}
	if !strings.Contains(lines[0].Text, "React 19") {
		t.Fatalf("unexpected focused line: %s", lines[0].Text)
	}
}
