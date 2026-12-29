package judge

import (
	"bufio"
	"bytes"
	"io"
	"math"
	"strconv"
	"unicode"
	"unicode/utf8"

	"soj/internal/repo"
)

type outputComparer struct {
	tolerant bool
	tol      float64
}

func newOutputComparer(p *repo.Problem) outputComparer {
	tol := p.FloatTolerance
	if tol <= 0 {
		tol = repo.DefaultFloatTolerance
	}
	return outputComparer{tolerant: p.Compare == repo.CompareTolerant, tol: tol}
}

// 两侧分块前进。缓冲区与行数、最长行和输出总量无关。
const compareBlock = 64 << 10

func (c outputComparer) compare(out, ans io.Reader) (bool, error) {
	a, b := bufio.NewReaderSize(out, compareBlock), bufio.NewReaderSize(ans, compareBlock)
	if c.tolerant {
		return compareWords(a, b, c.tol)
	}
	return compareLines(a, b)
}

// ReadSlice 一次至多取一块。两块完全相等时无需修剪或分配。
// 若分歧发生在跨块的行尾，必须验证剩余部分全为空白，避免误吞行中空格。
func compareLines(a, b *bufio.Reader) (bool, error) {
	for {
		x, ex := a.ReadSlice('\n')
		y, ey := b.ReadSlice('\n')
		if ex == nil && ey == nil && bytes.Equal(x, y) {
			continue
		}
		if ex != nil && ex != bufio.ErrBufferFull && ex != io.EOF {
			return false, ex
		}
		if ey != nil && ey != bufio.ErrBufferFull && ey != io.EOF {
			return false, ey
		}
		if ex == bufio.ErrBufferFull && ey == bufio.ErrBufferFull && bytes.Equal(x, y) {
			continue
		}
		if !bytes.Equal(bytes.TrimRight(x, " \t\r\n"), bytes.TrimRight(y, " \t\r\n")) {
			return false, nil
		}
		if ex == bufio.ErrBufferFull {
			ok, err := blankTail(a, false)
			if !ok || err != nil {
				return false, err
			}
		}
		if ey == bufio.ErrBufferFull {
			ok, err := blankTail(b, false)
			if !ok || err != nil {
				return false, err
			}
		}
		if ex == io.EOF {
			return blankTail(b, true)
		}
		if ey == io.EOF {
			return blankTail(a, true)
		}
	}
}

// all 为真时验证到文件结束，否则只验证到当前行末。
func blankTail(r *bufio.Reader, all bool) (bool, error) {
	for {
		line, err := r.ReadSlice('\n')
		if err != nil && err != bufio.ErrBufferFull && err != io.EOF {
			return false, err
		}
		if len(bytes.TrimRight(line, " \t\r\n")) != 0 {
			return false, nil
		}
		if err == io.EOF || (!all && err == nil) {
			return true, nil
		}
	}
}

// 与 strings.Fields 一样按 Unicode 空白分词。将超长 token 切成等长片段逐字节比较，
// 避免 Scanner 的单 token 上限和一次 ParseFloat 为超长错误输入复制整段内容。
func wordPart(r *bufio.Reader, buf []byte, continuation bool) ([]byte, bool, error) {
	buf = buf[:0]
	for len(buf) < compareBlock {
		c, err := r.ReadByte()
		if err == io.EOF && (len(buf) > 0 || continuation) {
			return buf, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		space := c == ' ' || c >= '\t' && c <= '\r'
		if c >= utf8.RuneSelf {
			_ = r.UnreadByte()
			ru, n, e := r.ReadRune()
			if e != nil {
				return nil, false, e
			}
			space = unicode.IsSpace(ru)
			if !space && n > 1 {
				buf = utf8.AppendRune(buf, ru)
				continue
			}
		}
		if space {
			if len(buf) > 0 || continuation {
				return buf, false, nil
			}
			continue
		}
		buf = append(buf, c)
	}
	return buf, true, nil
}

func compareWords(a, b *bufio.Reader, tol float64) (bool, error) {
	var x, y []byte
	var more bool
	for {
		var mx, my bool
		var ex, ey error
		x, mx, ex = wordPart(a, x, more)
		y, my, ey = wordPart(b, y, more)
		if ex != nil && ex != io.EOF {
			return false, ex
		}
		if ey != nil && ey != io.EOF {
			return false, ey
		}
		if ex == io.EOF || ey == io.EOF {
			return ex == ey, nil
		}
		if mx != my {
			return false, nil
		}
		if !bytes.Equal(x, y) {
			if more || mx {
				return false, nil
			}
			nx, errX := strconv.ParseFloat(string(x), 64)
			ny, errY := strconv.ParseFloat(string(y), 64)
			if errX != nil || errY != nil || math.IsNaN(nx) || math.IsNaN(ny) || math.Abs(nx-ny) > tol {
				return false, nil
			}
		}
		more = mx
	}
}
