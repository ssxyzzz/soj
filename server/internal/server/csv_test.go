package server

import (
	"bytes"
	"encoding/csv"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRenderCSV(t *testing.T) {
	out := string(renderCSV([][]string{{"排名", "用户名"}, {"1", `张三,"a"`}}))
	if !strings.HasPrefix(out, "\xEF\xBB\xBF排名,用户名\n") {
		t.Fatalf("BOM 或表头不符合预期: %q", out)
	}
	if !strings.Contains(out, `"张三,""a"""`) {
		t.Fatalf("逗号/引号未按 RFC 4180 转义: %q", out)
	}
}

// 公式注入中和（v0.103）：以 = + - @、制表符、回车开头的单元格前置单引号；
// 其余单元格原样，表头与普通数据不受影响。
func TestRenderCSVNeutralizesFormulas(t *testing.T) {
	dangerous := []string{"=1+1", "+8613800138000", "-2+3", "@SUM(A1:A9)", "\t=cmd", "\r=cmd",
		"=HYPERLINK(\"http://example.com\",\"点我\")", `-1' | od -d`, "@小王"}
	plain := []string{"张三", "a=b", "1-2", "user@host", "100", "0", "", "中文=1", "＝1", "'=1", `张三,"a"`}
	rows := [][]string{{"排名", "用户名", "答案"}}
	for i := range dangerous {
		rows = append(rows, []string{dangerous[i], plain[i%len(plain)], dangerous[len(dangerous)-1-i]})
	}
	rows = append(rows, plain)

	raw := renderCSV(rows)
	raw = bytes.TrimPrefix(raw, []byte("\xEF\xBB\xBF"))
	rd := csv.NewReader(bytes.NewReader(raw))
	rd.FieldsPerRecord = -1 // 末行是单列不等的普通单元格样本
	got, err := rd.ReadAll()
	if err != nil {
		t.Fatalf("导出结果应仍是合法 CSV: %v", err)
	}
	if len(got) != len(rows) {
		t.Fatalf("行数 = %d，期望 %d", len(got), len(rows))
	}
	for i, cell := range got[0] {
		if cell != rows[0][i] {
			t.Fatalf("表头被改动: %q", cell)
		}
	}
	isLead := func(s string) bool {
		return s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0]))
	}
	for i, want := range dangerous {
		// 第 0 列正序、第 2 列倒序各放一遍
		for col, cell := range map[int]string{0: got[i+1][0], 2: got[i+1][2]} {
			expect := want
			if col == 2 {
				expect = dangerous[len(dangerous)-1-i]
			}
			if cell != "'"+expect || isLead(cell) {
				t.Errorf("%q 导出为 %q，期望前置单引号", expect, cell)
			}
		}
	}
	for j, want := range plain {
		if cell := got[len(rows)-1][j]; cell != want {
			t.Errorf("普通单元格 %q 被改成 %q", want, cell)
		}
	}
	for i, cell := range got[1 : len(rows)-1] {
		if isLead(cell[1]) {
			t.Errorf("普通数据列出现公式起始符: %q", got[i+1])
		}
	}
}

func TestServeCSVDisposition(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	serveCSV(c, "期中考试_2026-10-18.csv", [][]string{{"a"}})
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "filename*=utf-8''") {
		t.Fatalf("中文文件名缺 RFC 5987 filename*: %q", cd)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
}

func TestCSVSafeName(t *testing.T) {
	if got := csvSafeName(`A/B:C*测试`); got != "A_B_C_测试" {
		t.Fatalf("csvSafeName = %q", got)
	}
}
