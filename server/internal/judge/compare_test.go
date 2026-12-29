package judge

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestStreamComparison(t *testing.T) {
	p := strings.Repeat("a", compareBlock-1)
	blanks := strings.Repeat(" \t\r", compareBlock)
	for _, tc := range []struct {
		name           string
		a, b           string
		tolerant, want bool
	}{
		{"空文件", "", "\r\n \n", false, true},
		{"中间空行", "a\n\nb", "a\nb", false, false},
		{"行首空白", " a\n", "a\n", false, false},
		{"内部空白种类", "a\tb", "a b", false, false},
		{"跨块行尾", p + blanks + "\nb", p + "\nb\n", false, true},
		{"跨块内部差异", p + " \nb", p + blanks + "x\nb", false, false},
		{"两侧跨块空白", p + blanks + "\nz", p + "\r" + blanks + "\nz", false, true},
		{"超长行末字节", p + p + "x", p + p + "y", false, false},
		{"整块缺换行", p + "a", p + "a\n", false, true},
		{"文末多行", p, p + "\n" + blanks + "\n\n", false, true},
		{"文末额外内容", p, p + "\n" + blanks + "\nz", false, false},
		{"宽容空白", "1.00001\t中\u3000文\n", "1  中 文", true, true},
		{"宽容长词", p + p + " 1", p + p + "\n1.00001", true, true},
		{"整块长词", p + "a", p + "a  ", true, true},
		{"宽容长词边界", p + "a 1", p + "a1", true, false},
		{"宽容长词差异", p + p + "x", p + p + "y", true, false},
		{"宽容非数字", "NaN", "1", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := outputComparer{tolerant: tc.tolerant, tol: 1e-4}
			if compareText(t, c, tc.a, tc.b) != tc.want || compareText(t, c, tc.b, tc.a) != tc.want {
				t.Fatal("流式比对不符合预期")
			}
		})
	}
	for _, tolerant := range []bool{false, true} {
		c := outputComparer{tolerant: tolerant, tol: 1e-4}
		broken := io.MultiReader(strings.NewReader("abc\n"), iotest.ErrReader(io.ErrUnexpectedEOF))
		if ok, err := c.compare(broken, strings.NewReader("abc\n")); ok || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("丢失读取异常 %v,%v", ok, err)
		}
	}
}

func FuzzCompareLines(f *testing.F) {
	f.Add("1\n2 \t\r\n\n", "1\n2")
	f.Add("a\n\nb", "a \nb")
	normalize := func(s string) string {
		lines := strings.Split(s, "\n")
		for i := range lines {
			lines[i] = strings.TrimRight(lines[i], " \t\r")
		}
		return strings.TrimRight(strings.Join(lines, "\n"), "\n")
	}
	f.Fuzz(func(t *testing.T, x, y string) {
		if len(x)+len(y) > 1<<20 {
			t.Skip()
		}
		if got := compareText(t, outputComparer{}, x, y); got != (normalize(x) == normalize(y)) {
			t.Error("与全文比对规则不符")
		}
	})
}
