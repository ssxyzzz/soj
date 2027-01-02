// Package courseware imports offline lessons. The originals are retained for export.
// The player receives self-contained HTML strings, never a same-origin asset URL.
package courseware

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"gopkg.in/yaml.v3"

	"soj/internal/archive"
)

const (
	MaxHTML     = 12 << 20
	MaxZIP      = 5 << 20
	maxUnpacked = 8 << 20
	maxRendered = 8 << 20
	maxPages    = 60
)

type Page struct {
	ID        string     `yaml:"id" json:"id" bson:"id"`
	Title     string     `yaml:"title" json:"title" bson:"title"`
	File      string     `yaml:"file" json:"-" bson:"-"`
	HTML      string     `yaml:"-" json:"html" bson:"html,omitempty"`
	Speech    *Script    `yaml:"-" json:"-" bson:"speech,omitempty"`
	Narration *Narration `yaml:"-" json:"narration,omitempty" bson:"narration,omitempty"`
}
type Lesson struct {
	Version  int      `yaml:"version" json:"-"`
	Title    string   `yaml:"title" json:"title"`
	Tags     []string `yaml:"tags" json:"tags"`
	Problems []int64  `yaml:"problems" json:"problems"`
	Pages    []Page   `yaml:"pages" json:"pages"`
}

var validID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$")
var types = map[string]string{
	".js": "text/javascript", ".css": "text/css", ".png": "image/png", ".svg": "image/svg+xml", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif", ".woff": "font/woff", ".woff2": "font/woff2",
}

func CheckSize(name string, size int64) error {
	if size <= 0 {
		return errors.New("课件文件为空")
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".html":
		if size > MaxHTML {
			return errors.New("单文件 HTML 超过 12 MiB")
		}
	case ".zip":
		if size > MaxZIP {
			return errors.New("ZIP 课件超过 5 MiB")
		}
	default:
		return errors.New("仅支持 .html 或 .zip")
	}
	return nil
}

func Parse(name string, raw []byte) (*Lesson, error) {
	if err := CheckSize(name, int64(len(raw))); err != nil {
		return nil, err
	}
	standalone := strings.EqualFold(path.Ext(name), ".html")
	files := map[string][]byte{"index.html": raw}
	if !standalone {
		var err error
		files, err = unpack(raw)
		if err != nil {
			return nil, err
		}
	}
	var l Lesson
	if data, ok := files["lesson.yaml"]; ok {
		if len(data) > 32<<10 {
			return nil, errors.New("lesson.yaml 超过 32 KiB")
		}
		if err := yaml.Unmarshal(data, &l); err != nil {
			return nil, fmt.Errorf("lesson.yaml 格式错误：%w", err)
		}
		if l.Version != 0 && l.Version != 1 {
			return nil, errors.New("仅支持第 1 版课件")
		}
		if len(l.Tags) > 12 || len(l.Problems) > 20 {
			return nil, errors.New("每课时最多 12 个知识点、20 道练习")
		}
	}
	if len(l.Pages) == 0 {
		for file := range files {
			if strings.HasSuffix(strings.ToLower(file), ".html") {
				l.Pages = append(l.Pages, Page{File: file})
			}
		}
		sort.Slice(l.Pages, func(i, j int) bool { return l.Pages[i].File < l.Pages[j].File })
	}
	if len(l.Pages) < 1 || len(l.Pages) > maxPages {
		return nil, errors.New("每个课件需要 1 至 60 页 HTML")
	}
	used := map[string]bool{}
	budget := maxRendered
	if standalone {
		budget = MaxHTML
	}
	for i := range l.Pages {
		p := &l.Pages[i]
		src, ok := files[p.File]
		if !ok || !strings.HasSuffix(strings.ToLower(p.File), ".html") || len(bytes.TrimSpace(src)) == 0 || !utf8.Valid(src) {
			return nil, fmt.Errorf("第 %d 页不存在、为空或不是 UTF-8 HTML：%s", i+1, p.File)
		}
		base := strings.TrimSuffix(path.Base(p.File), path.Ext(p.File))
		if p.ID == "" {
			p.ID = base
			if !validID.MatchString(base) {
				p.ID = fmt.Sprintf("p%d", i+1)
			}
		}
		if used[p.ID] || !validID.MatchString(p.ID) {
			return nil, fmt.Errorf("第 %d 页 ID 无效或重复，请用 1–48 位字母、数字、_ 或 -", i+1)
		}
		used[p.ID] = true
		doc, title, err := render(p.File, src, files, budget, standalone)
		if err != nil {
			return nil, fmt.Errorf("第 %d 页：%w", i+1, err)
		}
		p.HTML = doc
		if standalone {
			p.Narration, p.Speech, err = inspect(doc)
			if err != nil {
				return nil, err
			}
		}
		budget -= len(doc)
		p.Title = strings.TrimSpace(p.Title)
		if p.Title == "" {
			p.Title = title
		}
		if p.Title == "" {
			p.Title = base
		}
		if utf8.RuneCountInString(p.Title) > 100 {
			return nil, fmt.Errorf("第 %d 页标题超过 100 字", i+1)
		}
	}
	l.Title = strings.TrimSpace(l.Title)
	if l.Title == "" {
		l.Title = strings.TrimSuffix(path.Base(name), path.Ext(name))
		if len(l.Pages) == 1 && l.Pages[0].Title != "index" {
			l.Title = l.Pages[0].Title
		}
	}
	return &l, nil
}

// In-memory parsing only. Never extract an author-supplied path to disk.
func unpack(raw []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(z.File) > 180 {
		return nil, errors.New("ZIP 无效或超过 180 个条目")
	}
	files := map[string][]byte{}
	left := maxUnpacked
	for _, f := range z.File {
		n := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(n) || len(n) > 240 || strings.ContainsAny(n, "\\:\x00") || n == "." {
			return nil, errors.New("ZIP 内含非法路径")
		}
		if f.FileInfo().IsDir() || archive.IsPackagingJunk(path.Base(n)) || strings.HasPrefix(n, "__MACOSX/") {
			continue
		}
		if !f.Mode().IsRegular() || files[n] != nil {
			return nil, fmt.Errorf("重复或特殊文件：%s", n)
		}
		if f.UncompressedSize64 > uint64(left) {
			return nil, errors.New("课件解压后超过 8 MiB")
		}
		r, err := f.Open()
		if err != nil {
			return nil, errors.New("无法打开 ZIP 条目")
		}
		b, err := io.ReadAll(io.LimitReader(r, int64(left)+1))
		r.Close()
		if err != nil || len(b) > left {
			return nil, errors.New("课件损坏或解压后超过 8 MiB")
		}
		files[n] = b
		left -= len(b)
	}
	// Allow a single wrapping directory, keeping pages/ and assets/ intact.
	prefix := ""
	for name := range files {
		first, _, found := strings.Cut(name, "/")
		if !found || first == "pages" || first == "assets" || prefix != "" && prefix != first+"/" {
			prefix = ""
			break
		}
		prefix = first + "/"
	}
	out := map[string][]byte{}
	for name, b := range files {
		name = strings.TrimPrefix(name, prefix)
		ext := strings.ToLower(path.Ext(name))
		if name != "lesson.yaml" && ext != ".html" && types[ext] == "" {
			return nil, fmt.Errorf("不支持的文件：%s", name)
		}
		out[name] = b
	}
	return out, nil
}

var cssURL = regexp.MustCompile(`(?i)url\(\s*["']?([^)"'\s]+)["']?\s*\)`)
var errBudget = errors.New("内联资源后课件超过 8 MiB")

func resource(from, ref string, files map[string][]byte, budget int, stylesheet bool) (string, error) {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "#") {
		return ref, nil
	}
	u, err := url.Parse(ref)
	if err != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(ref, "/") {
		return "", fmt.Errorf("请把外部资源放入包内：%.120s", ref)
	}
	key := path.Join(path.Dir(from), u.Path)
	data, ok := files[key]
	mime := types[strings.ToLower(path.Ext(key))]
	if !ok || mime == "" {
		return "", fmt.Errorf("资源缺失：%.120s", ref)
	}
	if mime == "text/css" {
		if !stylesheet {
			return "", errors.New("样式表必须用 link 引用")
		}
		css, err := resolveCSS(key, string(data), files, budget)
		if err != nil {
			return "", err
		}
		data = []byte(css)
	}
	if base64.StdEncoding.EncodedLen(len(data)) > budget {
		return "", errBudget
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func resolveCSS(from, s string, files map[string][]byte, budget int) (string, error) {
	if strings.Contains(strings.ToLower(s), "@import") {
		return "", errors.New("请直接引用样式表，不支持 CSS @import")
	}
	var out strings.Builder
	last := 0
	refs := cssURL.FindAllStringSubmatchIndex(s, 501)
	if len(refs) > 500 {
		return "", errors.New("单个样式表最多引用 500 个资源")
	}
	for _, m := range refs {
		ref := s[m[2]:m[3]]
		uri, err := resource(from, ref, files, budget-out.Len(), false)
		if err != nil {
			return "", err
		}
		out.WriteString(s[last:m[2]])
		out.WriteString(uri)
		if out.Len() > budget {
			return "", errBudget
		}
		last = m[3]
	}
	out.WriteString(s[last:])
	return out.String(), nil
}

func render(name string, src []byte, files map[string][]byte, budget int, standalone bool) (string, string, error) {
	z := html.NewTokenizer(bytes.NewReader(src))
	var out strings.Builder
	var title, inside string
	for {
		if out.Len() > budget {
			return "", "", errBudget
		}
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return "", "", z.Err()
			}
			// 单 HTML 只校验，不重写内嵌音轨、标题实体或换行，下载与播放共用一份原文。
			if standalone {
				return string(src), strings.TrimSpace(title), nil
			}
			return out.String(), strings.TrimSpace(title), nil
		}
		switch kind {
		case html.StartTagToken, html.SelfClosingTagToken:
			var raw []byte
			if !standalone {
				raw = bytes.Clone(z.Raw())
			}
			t := z.Token()
			inside = t.Data
			switch t.Data {
			case "base", "iframe", "object", "embed", "frame", "form":
				return "", "", fmt.Errorf("不支持 <%s>，请使用独立离线页面", t.Data)
			}
			changed := false
			remaining := budget - out.Len()
			for i, a := range t.Attr {
				if t.Data == "meta" && a.Key == "http-equiv" && strings.EqualFold(strings.TrimSpace(a.Val), "refresh") {
					return "", "", errors.New("不支持自动跳转")
				}
				if a.Key == "srcset" {
					return "", "", errors.New("请使用 img src 并移除 srcset")
				}
				var v string
				var err error
				switch {
				case a.Key == "src" || a.Key == "poster" || a.Key == "href" && (t.Data == "link" || t.Data == "image" || t.Data == "use"):
					v, err = resource(name, a.Val, files, remaining, t.Data == "link")
				case a.Key == "style":
					v, err = resolveCSS(name, a.Val, files, remaining)
				case a.Key == "href" && t.Data == "a" && !strings.HasPrefix(a.Val, "#"):
					return "", "", errors.New("请在课时里关联练习，移除外部链接")
				default:
					continue
				}
				if err != nil {
					return "", "", err
				}
				remaining -= len(v)
				if remaining < 0 {
					return "", "", errBudget
				}
				t.Attr[i].Val = v
				changed = true
			}
			if standalone {
				continue
			}
			if changed {
				out.WriteString(t.String())
			} else {
				out.Write(raw)
			}
		case html.TextToken:
			if inside == "title" {
				title = string(z.Text())
				if !standalone {
					out.WriteString(html.EscapeString(title))
				}
			} else if inside == "style" {
				css, err := resolveCSS(name, string(z.Raw()), files, budget-out.Len())
				if err != nil {
					return "", "", err
				}
				if !standalone {
					out.WriteString(css)
				}
			} else if !standalone {
				out.Write(z.Raw())
			}
		default:
			inside = ""
			if !standalone {
				out.Write(z.Raw())
			}
		}
	}
}
