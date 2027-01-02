package courseware

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"unicode/utf8"
)

// Narration is public metadata. A segmented duration is a logical timeline,
// not the measured length of a specific voice.
type Narration struct {
	Duration  float64 `json:"duration" bson:"duration"`
	Chapters  int     `json:"chapters" bson:"chapters"`
	Steps     int     `json:"steps" bson:"steps"`
	Workshop  bool    `json:"workshop" bson:"workshop"`
	Version   string  `json:"version" bson:"version"`
	Segmented bool    `json:"segmented,omitempty" bson:"segmented,omitempty"`
}

// The server accepts only the approved script inside a manager's lesson.
// No synthesis endpoint accepts arbitrary text, paths or model parameters.
type Script struct {
	Lines []string `bson:"lines"`
	Speed float64  `bson:"speed"`
}

const stepMarker = `<meta name="soj-narration" content="mili-v1">`

func InspectNarration(doc string) *Narration {
	n, _, _ := inspect(doc)
	return n
}

func inspect(doc string) (*Narration, *Script, error) {
	segmented := strings.Contains(doc, stepMarker)
	var invalid error
	if segmented {
		invalid = errors.New("分步配音讲稿或时间轴无效，请用 SOJ 生成器检查课件")
	} else if !strings.Contains(doc, `<audio id="sound"`) || !strings.Contains(doc, "data:audio/mpeg;base64,") {
		return nil, nil, nil
	}
	_, tail, ok := strings.Cut(doc, `<script type="application/json" id="trace">`)
	raw, _, closed := strings.Cut(tail, "</script>")
	if !ok || !closed || len(raw) > 2<<20 || !strings.Contains(doc, `id="seek"`) {
		return nil, nil, invalid
	}
	var trace struct {
		Duration, Speed float64
		Chapters        map[string]string
		Steps           []struct {
			Start, VoiceEnd, Pause float64
			Say, Caption           string
		}
		Segments map[string]map[string]int
	}
	if json.Unmarshal([]byte(raw), &trace) != nil || trace.Duration <= 0 || trace.Duration > 86400 || len(trace.Steps) == 0 || len(trace.Steps) > 1000 || len(trace.Chapters) == 0 || len(trace.Chapters) > 100 {
		return nil, nil, invalid
	}
	var script *Script
	if segmented {
		if len(trace.Steps) > 240 || trace.Speed < .7 || trace.Speed > 1.4 || trace.Duration > 2400 || strings.Contains(doc, "data:audio/") {
			return nil, nil, invalid
		}
		script = &Script{Speed: trace.Speed}
		at := 0.
		for _, step := range trace.Steps {
			line := strings.TrimSpace(step.Say)
			if line == "" || utf8.RuneCountInString(line) > 120 || strings.ContainsRune(line, 0) || strings.TrimSpace(step.Caption) == "" ||
				math.Abs(step.Start-at) > .002 || step.VoiceEnd <= step.Start || step.VoiceEnd-step.Start > 60 || step.Pause < 0 || step.Pause > 5 {
				return nil, nil, invalid
			}
			script.Lines = append(script.Lines, line)
			at = step.VoiceEnd + step.Pause
		}
		if math.Abs(at-trace.Duration) > .002 {
			return nil, nil, invalid
		}
	}
	hash := sha256.Sum256([]byte(doc))
	return &Narration{Duration: trace.Duration, Chapters: len(trace.Chapters), Steps: len(trace.Steps), Workshop: len(trace.Segments) > 0, Version: hex.EncodeToString(hash[:12]), Segmented: segmented}, script, nil
}
