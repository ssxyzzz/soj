package courseware

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// Narration 只用于展示和按课件版本记忆播放位置，不参与权限或计分。
type Narration struct {
	Duration float64 `json:"duration" bson:"duration"`
	Chapters int     `json:"chapters" bson:"chapters"`
	Steps    int     `json:"steps" bson:"steps"`
	Workshop bool    `json:"workshop" bson:"workshop"`
	Version  string  `json:"version" bson:"version"`
}

// InspectNarration 只读 SOJ 有声课件的固定标记和讲稿，不解析音轨或运行课件代码。
// 非有声课件与自定义 HTML 使用通用播放器。
func InspectNarration(doc string) *Narration {
	if !strings.Contains(doc, `<audio id="sound"`) || !strings.Contains(doc, `id="seek"`) || !strings.Contains(doc, "data:audio/mpeg;base64,") {
		return nil
	}
	_, tail, found := strings.Cut(doc, `<script type="application/json" id="trace">`)
	if !found {
		return nil
	}
	raw, _, found := strings.Cut(tail, "</script>")
	if !found || len(raw) > 2<<20 {
		return nil
	}
	var trace struct {
		Duration float64
		Chapters map[string]string
		Steps    []struct{}
		Segments map[string]map[string]int
	}
	if json.Unmarshal([]byte(raw), &trace) != nil || trace.Duration <= 0 || trace.Duration > 86400 || len(trace.Steps) == 0 || len(trace.Steps) > 1000 || len(trace.Chapters) == 0 || len(trace.Chapters) > 100 {
		return nil
	}
	hash := sha256.Sum256([]byte(doc))
	return &Narration{Duration: trace.Duration, Chapters: len(trace.Chapters), Steps: len(trace.Steps), Workshop: len(trace.Segments) > 0, Version: hex.EncodeToString(hash[:12])}
}
