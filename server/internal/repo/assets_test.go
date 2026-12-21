package repo

// 题面资产改写纯函数单测（v0.31）：相对引用改写、导出逆改写（互逆往返）、外链提取、
// 文件名形状校验。题面附件（v0.104.11）：原名清洗、库内名形状、zip 内容校验、
// 落库幂等与预算分账、导出逆改写。

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"soj/internal/testdata"
)

// fakeHex 造一个合法形状的 hex32 资产名（内容随意，形状即契约）。
func fakeHex(seed byte) string {
	sum := sha256.Sum256([]byte{seed})
	return hex.EncodeToString(sum[:16])
}

func TestRewriteRelativeAssetRefs(t *testing.T) {
	x, y := fakeHex(1)+".png", fakeHex(2)+".gif"
	md := "![a](assets/x.png) ![](./assets/y.gif) ![缺](assets/missing.png) 文字里的 assets/x.png 引用"
	out := RewriteRelativeAssetRefs(md, 7, func(ref string) (string, bool) {
		switch ref {
		case "x.png":
			return x, true
		case "y.gif":
			return y, true
		}
		return "", false
	})
	if !strings.Contains(out, "(/problems/7/assets/"+x+")") {
		t.Fatalf("相对引用未改写: %s", out)
	}
	if !strings.Contains(out, "(/problems/7/assets/"+y+")") {
		t.Fatalf("./ 前缀引用未改写: %s", out)
	}
	if !strings.Contains(out, "assets/missing.png") {
		t.Fatalf("未命中的引用应原样保留: %s", out)
	}
	// 纯文本里的 assets/x.png 也随映射改写（同一 token，形态无关）——记录该口径
	if !strings.Contains(out, "/problems/7/assets/"+x) {
		t.Fatalf("纯文本引用也应改写: %s", out)
	}
}

func TestRewriteSiteAssetsToRelative(t *testing.T) {
	own := fakeHex(3) + ".png"
	other := fakeHex(4) + ".webp"
	hosted := fakeHex(5) + ".gif"
	md := "![i](/problems/7/assets/" + own + ") " +
		"![外题](/problems/8/assets/" + other + ") " +
		`<img src="https://soj.example.com/problems/7/assets/` + hosted + `">`
	out := RewriteSiteAssetsToRelative(md, 7)
	if !strings.Contains(out, "(assets/"+own+")") {
		t.Fatalf("本题站内 URL 未逆改写: %s", out)
	}
	if !strings.Contains(out, "assets/"+hosted) || strings.Contains(out, "soj.example.com/problems/7") {
		t.Fatalf("带域名的站内 URL 未逆改写: %s", out)
	}
	if !strings.Contains(out, "/problems/8/assets/"+other) {
		t.Fatalf("他题资产引用不应改写: %s", out)
	}
}

// 导出逆改写与导入改写互逆：assets/名 → 站内 → assets/名（跨实例迁移往返自包含）。
func TestRewriteRoundTrip(t *testing.T) {
	name := fakeHex(6) + ".png"
	orig := "![图](assets/" + name + ")"
	site := RewriteRelativeAssetRefs(orig, 9, func(string) (string, bool) { return name, true })
	if got := RewriteSiteAssetsToRelative(site, 9); got != orig {
		t.Fatalf("往返不一致:\n%q\n%q", orig, got)
	}
}

func TestExtractExternalImageURLs(t *testing.T) {
	md := "![a](https://x.example/1.png)\n" +
		`<img src="https://y.example/2.png" alt="z">` + "\n" +
		"![重复](https://x.example/1.png)\n" +
		"![站内](/problems/1/assets/" + fakeHex(7) + ".png)\n" +
		"![相对](assets/local.png)\n" +
		`<img src="https://z.example/3.jpg">`
	got := ExtractExternalImageURLs(md)
	want := []string{"https://x.example/1.png", "https://y.example/2.png", "https://z.example/3.jpg"}
	if len(got) != len(want) {
		t.Fatalf("外链提取 got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("外链提取顺序/去重: got %v want %v", got, want)
		}
	}
}

func TestValidAssetName(t *testing.T) {
	ok := []string{fakeHex(8) + ".png", fakeHex(9) + ".jpeg", fakeHex(10) + ".webp"}
	for _, n := range ok {
		if !ValidAssetName(n) {
			t.Fatalf("%q 应合法", n)
		}
	}
	bad := []string{
		"x.png", fakeHex(11) + ".svg", fakeHex(12) + ".php", fakeHex(13) + ".png/../x.png",
		"../../etc/passwd.png", fakeHex(14) + ".PNG", strings.Repeat("a", 33) + ".png", "",
	}
	for _, n := range bad {
		if ValidAssetName(n) {
			t.Fatalf("%q 应被拒", n)
		}
	}
}

// ---- 题面附件（v0.104.11）----

// testZipBytes 内存里打一个真实 zip。
func testZipBytes(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// sparseAsset 在本题资产目录落一个指定大小的稀疏文件（预算判定只看 Size，不占磁盘）。
func sparseAsset(t *testing.T, dataDir string, pid int64, name string, size int64) {
	t.Helper()
	p := filepath.Join(dataDir, strconv.FormatInt(pid, 10), "assets", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
}

func TestSanitizeAttachmentName(t *testing.T) {
	cases := map[string]string{ // 上传件原名 → 下载文件名（"" = 拒绝）
		"string.zip":                     "string.zip",
		"travel.ZIP":                     "travel.zip",
		" card.zip ":                     "card.zip",
		"CSP-J-2026-回文串 大样例.zip":         "CSP-J-2026-回文串-大样例.zip",
		`C:\Users\a\样本(1).zip`:           "样本-1.zip",
		"/tmp/x/string.zip":              "string.zip",
		"../../../etc/passwd.zip":        "passwd.zip",
		"a.b.c.zip":                      "a.b.c.zip",
		"..zip":                          "",
		".zip":                           "",
		"(()).zip":                       "",
		"____.zip":                       "",
		"":                               "",
		strings.Repeat("长", 60) + ".zip": strings.Repeat("长", 48) + ".zip",
	}
	for in, want := range cases {
		got, ok := SanitizeAttachmentName(in)
		if want == "" {
			if ok {
				t.Errorf("%q 应被拒，得到 %q", in, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("SanitizeAttachmentName(%q) = %q, %v；want %q", in, got, ok, want)
		}
		if !ValidAttachmentName(fakeHex(1) + "." + got) {
			t.Errorf("清洗结果 %q 不符合库内名形状", got)
		}
	}
}

func TestAttachmentNameShape(t *testing.T) {
	long := strings.Repeat("a", 48)
	cases := map[string]string{
		fakeHex(1) + ".string.zip":             "string.zip",
		fakeHex(2) + ".CSP-J-2026-回文串-大样例.zip": "CSP-J-2026-回文串-大样例.zip",
		fakeHex(3) + ".a.b.zip":                "a.b.zip",
		fakeHex(4) + "." + long + ".zip":       long + ".zip",
	}
	for name, want := range cases {
		got, ok := AttachmentDisplayName(name)
		if !ok || !ValidAttachmentName(name) || got != want {
			t.Errorf("附件名 %q：display=%q ok=%v valid=%v；want %q", name, got, ok, ValidAttachmentName(name), want)
		}
	}
	bad := []string{
		"string.zip", fakeHex(5) + ".zip", // 缺哈希段 / 缺原名
		fakeHex(6) + "..hidden.zip", // 原名以点开头
		"../" + fakeHex(7) + ".a.zip", fakeHex(8) + ".a/b.zip", fakeHex(9) + `.a\b.zip`,
		fakeHex(10) + ".a b.zip", fakeHex(11) + ".a(1).zip", // 空白 / Markdown 定界符
		fakeHex(12) + ".a.zip.exe", fakeHex(13) + ".a.png",
		strings.Repeat("A", 32) + ".a.zip", // 哈希段大写
		fakeHex(14) + "." + long + "a.zip", // 原名超长
		fakeHex(15) + ".string.ZIP", "", "x",
	}
	for _, name := range bad {
		if _, ok := AttachmentDisplayName(name); ok || ValidAttachmentName(name) {
			t.Errorf("%q 应被拒", name)
		}
	}
	// 图片名与附件名形状互不串门
	img := fakeHex(16) + ".png"
	if _, ok := AttachmentDisplayName(img); ok || !ValidAssetName(img) {
		t.Errorf("图片名不应被当作附件: %q", img)
	}
	if att := fakeHex(17) + ".png.zip"; ValidAssetName(att) {
		t.Errorf("附件名不应被当作图片: %q", att)
	}
}

func TestValidZip(t *testing.T) {
	if !ValidZip(testZipBytes(t, "string/1.in", "3\n")) {
		t.Fatal("真实 zip 应合法")
	}
	// 空归档（只有结束记录）：zip.NewWriter 不写任何条目即为该形态
	var empty bytes.Buffer
	if err := zip.NewWriter(&empty).Close(); err != nil {
		t.Fatal(err)
	}
	if !ValidZip(empty.Bytes()) {
		t.Fatalf("空归档应合法（%d 字节）", empty.Len())
	}
	for _, b := range [][]byte{
		nil, []byte("PK"), []byte("<html>not a zip</html>"), []byte("PK\x03\x04garbage"),
	} {
		if ValidZip(b) {
			t.Errorf("%q 应被拒", truncateRunes(string(b), 40))
		}
	}
}

func TestSaveAttachment(t *testing.T) {
	dir := t.TempDir()
	store := testdata.NewLocalFS(dir)
	zipA := testZipBytes(t, "string/1.in", "3\n")
	zipB := testZipBytes(t, "string/1.in", "4\n")

	name, err := SaveAttachment(dir, store, 7, `C:\x\样例 data.zip`, zipA)
	if err != nil {
		t.Fatalf("SaveAttachment: %v", err)
	}
	if display, ok := AttachmentDisplayName(name); !ok || display != "样例-data.zip" {
		t.Fatalf("库内名 %q 还原名 = %q, %v", name, display, ok)
	}
	got, err := testdata.ReadAll(store, 7, "assets/"+name)
	if err != nil || !bytes.Equal(got, zipA) {
		t.Fatalf("落盘内容不一致: err=%v", err)
	}
	// 内容寻址：同内容同原名 → 同名；换内容 → 换名；换原名 → 换名
	if again, _ := SaveAttachment(dir, store, 7, "样例-data.zip", zipA); again != name {
		t.Fatalf("同内容重复上传应幂等: %q vs %q", again, name)
	}
	if other, _ := SaveAttachment(dir, store, 7, "样例 data.zip", zipB); other == name {
		t.Fatal("换内容应换库内名")
	}
	if renamed, _ := SaveAttachment(dir, store, 7, "样例-改.zip", zipA); renamed == name || !strings.HasSuffix(renamed, ".样例-改.zip") {
		t.Fatalf("换原名应换库内名: %q", renamed)
	}

	// 拒绝态：坏名 / 非 zip / 超单文件上限
	if _, err := SaveAttachment(dir, store, 7, "()()().zip", zipA); !errors.Is(err, ErrAttachmentName) {
		t.Fatalf("坏名应 ErrAttachmentName，得到 %v", err)
	}
	if _, err := SaveAttachment(dir, store, 7, "lie.zip", []byte("<html/>")); !errors.Is(err, ErrAttachmentType) {
		t.Fatalf("伪装 zip 应 ErrAttachmentType，得到 %v", err)
	}
	if _, err := SaveAttachment(dir, store, 7, "big.zip", make([]byte, AttachmentMaxFileBytes+1)); !errors.Is(err, ErrAttachmentTooBig) {
		t.Fatalf("超单文件上限应 ErrAttachmentTooBig，得到 %v", err)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "7", "assets", "*")); len(files) != 3 {
		t.Fatalf("被拒的不应落盘，应恰 3 个附件，得到 %v", files)
	}
}

// 预算分账：附件只按 .zip 计入 64MB 额度，图片不占附件额度、附件也不占图片额度。
func TestAttachmentBudgetSeparateFromImages(t *testing.T) {
	dir := t.TempDir()
	store := testdata.NewLocalFS(dir)
	zipA := testZipBytes(t, "string/1.in", "3\n")
	zipB := testZipBytes(t, "string/1.in", "4\n")

	sparseAsset(t, dir, 7, fakeHex(1)+".png", 64<<20) // 64MB 图片：不占附件额度
	if _, att := assetsUsedBytes(dir, 7); att != 0 {
		t.Fatalf("图片不应计入附件用量: %d", att)
	}
	if _, err := SaveAttachment(dir, store, 7, "a.zip", zipA); err != nil {
		t.Fatalf("图片占满也不该挡附件: %v", err)
	}
	sparseAsset(t, dir, 7, fakeHex(2)+".old.zip", AttachmentMaxTotalBytes) // 附件额度占满
	if _, err := SaveAttachment(dir, store, 7, "b.zip", zipB); !errors.Is(err, ErrAttachmentQuota) {
		t.Fatalf("附件额度占满应 ErrAttachmentQuota，得到 %v", err)
	}
	if _, err := SaveAttachment(dir, store, 7, "a.zip", zipA); err != nil {
		t.Fatalf("同内容重复上传不应被预算挡: %v", err)
	}
	img, att := assetsUsedBytes(dir, 7)
	if img != 64<<20 || att != AttachmentMaxTotalBytes+int64(len(zipA)) {
		t.Fatalf("分账读数 img=%d att=%d", img, att)
	}
	// 目录不存在 = 0
	if img, att := assetsUsedBytes(dir, 8); img != 0 || att != 0 {
		t.Fatalf("无资产目录应为 0，得到 %d / %d", img, att)
	}
}

func TestRewriteSiteAssetsToRelativeAttachment(t *testing.T) {
	att := fakeHex(21) + ".string.zip"
	other := fakeHex(22) + ".card.zip"
	img := fakeHex(23) + ".png"
	md := "[样例](/problems/7/assets/" + att + ") [他题](/problems/8/assets/" + other + ") ![图](/problems/7/assets/" + img + ")"
	out := RewriteSiteAssetsToRelative(md, 7)
	if !strings.Contains(out, "(assets/"+att+")") {
		t.Fatalf("本题附件 URL 未逆改写: %s", out)
	}
	if !strings.Contains(out, "/problems/8/assets/"+other+")") {
		t.Fatalf("他题附件引用不应改写: %s", out)
	}
	if !strings.Contains(out, "(assets/"+img+")") {
		t.Fatalf("图片逆改写不应受影响: %s", out)
	}
	// 与导入改写互逆
	orig := "[样例](assets/" + att + ")"
	site := RewriteRelativeAssetRefs(orig, 9, func(string) (string, bool) { return att, true })
	if got := RewriteSiteAssetsToRelative(site, 9); got != orig {
		t.Fatalf("往返不一致:\n%q\n%q", orig, got)
	}
}
