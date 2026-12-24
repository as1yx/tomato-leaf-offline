// Package knowledge holds an offline index of the project material.
//
// The assistant window answers questions about the project. To keep every
// answer traceable, the passages of the repository are indexed once and the
// relevant ones are retrieved for each question. The retrieval runs fully
// offline, so the window keeps working without a language model.
package knowledge

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Chunk is one passage of the indexed material.
type Chunk struct {
	ID    int    `json:"id"`
	Path  string `json:"path"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

// Index is the stored corpus of the project material.
type Index struct {
	Version int     `json:"version"`
	BuiltAt string  `json:"builtAt"`
	Source  string  `json:"source"`
	Files   int     `json:"files"`
	Chunks  []Chunk `json:"chunks"`

	postings map[string][]posting
	pathHits map[string][]int
	stemHits map[string][]int
	lengths  []float64
	avgLen   float64
}

// posting is one occurrence of a term in a chunk.
type posting struct {
	id int
	tf int
}

// Hit is one search result.
type Hit struct {
	Chunk Chunk   `json:"chunk"`
	Score float64 `json:"score"`
}

// Line is one line of the material that answers the question.
type Line struct {
	Path  string  `json:"path"`
	Line  int     `json:"line"`
	Kind  string  `json:"kind"`
	Text  string  `json:"text"`
	Score float64 `json:"score"`
}

// Load reads an index from disk and prepares the inverted index.
func Load(path string) (*Index, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var idx Index
	if err := json.Unmarshal(raw, &idx); err != nil {
		return nil, err
	}
	idx.prepare()
	return &idx, nil
}

// prepare builds the inverted index and the length statistics.
func (idx *Index) prepare() {
	idx.postings = make(map[string][]posting, len(idx.Chunks)*8)
	idx.pathHits = make(map[string][]int)
	idx.stemHits = make(map[string][]int)
	idx.lengths = make([]float64, len(idx.Chunks))
	total := 0
	for i := range idx.Chunks {
		chunk := &idx.Chunks[i]
		chunk.ID = i
		tokens := Tokenize(chunk.Text)
		idx.lengths[i] = float64(len(tokens))
		total += len(tokens)
		counts := make(map[string]int, len(tokens))
		for _, token := range tokens {
			counts[token]++
		}
		for token, tf := range counts {
			idx.postings[token] = append(idx.postings[token], posting{id: i, tf: tf})
		}
		// The file name and the title are indexed as well, so that a question
		// about a file finds that file even when the passage text differs.
		for _, token := range unique(Tokenize(chunk.Path + " " + chunk.Title)) {
			idx.pathHits[token] = append(idx.pathHits[token], i)
		}
		stem := strings.ToLower(strings.TrimSuffix(filepath.Base(chunk.Path), filepath.Ext(chunk.Path)))
		for _, token := range unique(Tokenize(stem)) {
			idx.stemHits[token] = append(idx.stemHits[token], i)
		}
	}
	if len(idx.Chunks) > 0 {
		idx.avgLen = float64(total) / float64(len(idx.Chunks))
	}
}

// Search returns the passages that match the question best. The ranking is
// BM25 over the indexed chunks.
func (idx *Index) Search(query string, top int) []Hit {
	if idx == nil || len(idx.Chunks) == 0 || top <= 0 {
		return nil
	}
	tokens := Tokenize(query)
	if len(tokens) == 0 {
		return nil
	}
	weight := make(map[string]int, len(tokens))
	for _, token := range tokens {
		weight[token]++
	}
	total := len(idx.Chunks)
	scores := make([]float64, total)
	for token, occurrences := range weight {
		post := idx.postings[token]
		if len(post) == 0 {
			continue
		}
		df := float64(len(post))
		idf := math.Log(1 + (float64(total)-df+0.5)/(df+0.5))
		queryWeight := idf * (1 + math.Log(float64(occurrences)))
		for _, p := range post {
			length := idx.lengths[p.id]
			norm := 1 - 0.75 + 0.75*length/idx.avgLen
			if norm <= 0 {
				norm = 1
			}
			tf := float64(p.tf)
			scores[p.id] += queryWeight * (tf * 2.2) / (tf + 1.2*norm)
		}
		for _, id := range idx.pathHits[token] {
			scores[id] += 0.8 * queryWeight
		}
		for _, id := range idx.stemHits[token] {
			scores[id] += 3 * queryWeight
		}
	}
	type scored struct {
		id    int
		score float64
	}
	ranked := make([]scored, 0, total)
	for id, score := range scores {
		if score > 0 {
			ranked = append(ranked, scored{id: id, score: score})
		}
	}
	sort.Slice(ranked, func(a, b int) bool {
		if ranked[a].score == ranked[b].score {
			return idx.Chunks[ranked[a].id].Path < idx.Chunks[ranked[b].id].Path
		}
		return ranked[a].score > ranked[b].score
	})
	if len(ranked) > top {
		ranked = ranked[:top]
	}
	hits := make([]Hit, 0, len(ranked))
	for _, item := range ranked {
		hits = append(hits, Hit{Chunk: idx.Chunks[item.id], Score: item.score})
	}
	return hits
}

// Focus picks the lines of the retrieved passages that match the question
// best, so that an answer without a language model quotes the relevant
// sentences instead of whole passages.
func (idx *Index) Focus(query string, hits []Hit, maxLines int) []Line {
	if idx == nil || len(hits) == 0 || maxLines <= 0 {
		return nil
	}
	total := float64(len(idx.Chunks))
	weights := make(map[string]float64)
	for _, token := range unique(Tokenize(query)) {
		df := float64(len(idx.postings[token]))
		if df == 0 {
			continue
		}
		weights[token] = math.Log(1 + (total-df+0.5)/(df+0.5))
	}
	if len(weights) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var lines []Line
	for rank, hit := range hits {
		// The passages are ranked, so the lines of the best passage count more.
		rankWeight := 1 / (1 + 0.45*float64(rank))
		for offset, raw := range strings.Split(hit.Chunk.Text, "\n") {
			text := strings.TrimSpace(raw)
			if len(text) < 12 || isNoise(text) {
				continue
			}
			number := hit.Chunk.Start + offset
			key := hit.Chunk.Path + ":" + strconv.Itoa(number)
			if seen[key] {
				continue
			}
			counts := make(map[string]int)
			for _, token := range Tokenize(text) {
				counts[token]++
			}
			score := 0.0
			for token, weight := range weights {
				if count := counts[token]; count > 0 {
					score += weight * (1 + math.Log(float64(count)))
				}
			}
			score *= rankWeight
			if score <= 0 {
				continue
			}
			seen[key] = true
			if len(text) > 220 {
				text = text[:220] + "…"
			}
			lines = append(lines, Line{
				Path: hit.Chunk.Path, Line: number, Kind: hit.Chunk.Kind,
				Text: text, Score: score,
			})
		}
	}
	sort.Slice(lines, func(a, b int) bool {
		if lines[a].Score == lines[b].Score {
			return lines[a].Line < lines[b].Line
		}
		return lines[a].Score > lines[b].Score
	})
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	sort.SliceStable(lines, func(a, b int) bool {
		if lines[a].Path == lines[b].Path {
			return lines[a].Line < lines[b].Line
		}
		return lines[a].Path < lines[b].Path
	})
	return lines
}

// Tokenize splits text into search terms. Latin words stay whole, Chinese
// text becomes single characters and character pairs so that a question can
// match the wording of the material.
func Tokenize(text string) []string {
	var tokens []string
	var word strings.Builder
	previous := rune(0)
	flush := func() {
		if word.Len() >= 2 {
			tokens = append(tokens, word.String())
		}
		word.Reset()
	}
	for _, r := range strings.ToLower(text) {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'):
			word.WriteRune(r)
			previous = 0
		case isCJK(r):
			flush()
			tokens = append(tokens, string(r))
			if previous != 0 {
				tokens = append(tokens, string(previous)+string(r))
			}
			previous = r
		default:
			flush()
			previous = 0
		}
	}
	flush()
	return tokens
}

// isNoise reports whether a line is session bookkeeping rather than content.
func isNoise(text string) bool {
	for _, prefix := range []string{"Edited ", "Worked for ", "Show ", "Created ", "Updated ", "Deleted "} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

// unique removes the repeated terms of a list.
func unique(tokens []string) []string {
	seen := make(map[string]bool, len(tokens))
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if seen[token] {
			continue
		}
		seen[token] = true
		out = append(out, token)
	}
	return out
}

// isCJK reports whether the rune belongs to a Chinese or Japanese script.
func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r)
}
