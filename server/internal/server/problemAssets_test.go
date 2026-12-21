package server

// 资产可见性判定纯测（v0.31）：与 GetProblem 的 404 条款同口径——隐藏题对非特权一律
// 拒、未发布赛事隐藏期拒（running 放行）、特权全放行。
//
// 题面附件（v0.104.11）HTTP 级：下载响应头 / 可见性 / 名字形状纵深防御；上传端点的
// 登录、权限、各拒绝态、幂等与单题预算。路由在测试里按生产同口径自挂。

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

func TestAssetViewDenied(t *testing.T) {
	running, scheduled := contestLock{Phase: "running"}, contestLock{Phase: "scheduled"}
	cases := []struct {
		name       string
		hidden     bool
		privileged bool
		lk         *contestLock
		want       bool
	}{
		{"公开题无锁", false, false, nil, false},
		{"公开题赛时", false, false, &running, false},
		{"公开题隐藏期", false, false, &scheduled, true},
		{"隐藏题学生", true, false, nil, true},
		{"隐藏题赛时学生", true, false, &running, true},
		{"隐藏题特权", true, true, nil, false},
		{"隐藏期特权", false, true, &scheduled, false},
	}
	for _, c := range cases {
		if got := assetViewDenied(c.hidden, c.privileged, c.lk); got != c.want {
			t.Fatalf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

// ---- 题面附件（v0.104.11）----

// testZipBody 内存里打一个真实 zip。
func testZipBody(t *testing.T, name, body string) []byte {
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

// newAttachmentEngine 按生产同口径挂两条路由：公开读取在根路径、上传在 authed。
func newAttachmentEngine(h *Handlers) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/problems/:id/assets/:file", AuthOptional(h), h.ServeProblemAsset)
	authed := r.Group("/api", AuthRequired(h))
	authed.POST("/problems/:id/assets",
		RequirePermAny(repo.PermProblemEditAll, repo.PermProblemEditOwn), h.UploadProblemAttachment)
	return r
}

func assetGet(r *gin.Engine, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestServeProblemAttachment(t *testing.T) {
	f := baseFake()
	f.problems[7] = &repo.Problem{ID: 7, Title: "附件题"}
	f.problems[8] = &repo.Problem{ID: 8, Title: "隐藏附件题", Hidden: true}
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	h := newTestHandlers(f)
	h.cfg.DataDir = t.TempDir()
	rootTok := f.addUser(h, 1, "root", repo.RoleRoot, 0)
	r := newAttachmentEngine(h)

	zipBody := testZipBody(t, "string/1.in", "3\n")
	name, err := repo.SaveAttachment(h.cfg.DataDir, h.provider(), 7, "string.zip", zipBody)
	if err != nil {
		t.Fatal(err)
	}
	cnName, err := repo.SaveAttachment(h.cfg.DataDir, h.provider(), 7, "回文串样例.zip", zipBody)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := repo.SaveAttachment(h.cfg.DataDir, h.provider(), 8, "secret.zip", zipBody)
	if err != nil {
		t.Fatal(err)
	}
	// 同目录的一张图：附件分支不得影响图片下发
	png := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
	sum := sha256.Sum256(png)
	imgName := hex.EncodeToString(sum[:16]) + ".png"
	if err := h.provider().WriteFile(7, "assets/"+imgName, png); err != nil {
		t.Fatal(err)
	}

	// 附件：zip 类型 + attachment + 还原成原名的下载文件名 + nosniff + immutable
	w := assetGet(r, "/problems/7/assets/"+name, "")
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), zipBody) {
		t.Fatalf("附件应 200 且逐字节一致：状态 %d", w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != "application/zip" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := w.Header().Get("Content-Disposition"); got != "attachment; filename=string.zip" {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := w.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("Cache-Control = %q", got)
	}
	// 中文原名：RFC 5987
	w = assetGet(r, "/problems/7/assets/"+cnName, "")
	if cd := w.Header().Get("Content-Disposition"); w.Code != http.StatusOK || !strings.HasPrefix(cd, "attachment; filename*=utf-8''") {
		t.Errorf("中文原名应走 RFC 5987：状态 %d，Content-Disposition = %q", w.Code, cd)
	}

	// 可见性跟随题面：隐藏题的附件游客 404、特权 200
	if w := assetGet(r, "/problems/8/assets/"+secret, ""); w.Code != http.StatusNotFound {
		t.Errorf("隐藏题附件对游客应 404，实际 %d", w.Code)
	}
	if w := assetGet(r, "/problems/8/assets/"+secret, rootTok); w.Code != http.StatusOK {
		t.Errorf("隐藏题附件对特权应 200，实际 %d", w.Code)
	}

	// 名字形状纵深防御：不合规一律 404（与是否存在无关）
	hashPart := strings.SplitN(name, ".", 2)[0]
	for _, bad := range []string{
		"string.zip", hashPart + ".zip", hashPart + "..x.zip", hashPart + ".x.zip.exe",
		strings.TrimSuffix(name, ".zip") + ".png", "../../etc/passwd", "%2e%2e%2f" + name,
	} {
		if w := assetGet(r, "/problems/7/assets/"+bad, ""); w.Code != http.StatusNotFound {
			t.Errorf("名字 %q 应 404，实际 %d", bad, w.Code)
		}
	}
	// 形状合规但未落库 / 题目不存在 → 404
	ghost, _ := repo.SanitizeAttachmentName("ghost.zip")
	if w := assetGet(r, "/problems/7/assets/"+hashPart+"."+ghost, ""); w.Code != http.StatusNotFound {
		t.Errorf("未落库的附件应 404，实际 %d", w.Code)
	}
	if w := assetGet(r, "/problems/99/assets/"+name, ""); w.Code != http.StatusNotFound {
		t.Errorf("题目不存在应 404，实际 %d", w.Code)
	}
	// 图片照旧：原类型、不带 attachment
	w = assetGet(r, "/problems/7/assets/"+imgName, "")
	if ct, cd := w.Header().Get("Content-Type"), w.Header().Get("Content-Disposition"); w.Code != http.StatusOK || ct != "image/png" || cd != "" {
		t.Errorf("图片应 image/png 且无 Content-Disposition：状态 %d，%q，%q", w.Code, ct, cd)
	}
}

func TestUploadProblemAttachment(t *testing.T) {
	f := baseFake()
	f.problems[7] = &repo.Problem{ID: 7, Title: "附件题", CreatedBy: 10}
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	f.roles["teacher"] = &repo.Role{ID: "teacher", Perms: []string{repo.PermProblemEditOwn}}
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	h := newTestHandlers(f)
	h.cfg.DataDir = t.TempDir() // 不预置 store：覆盖 provider() 的惰性构造路径
	rootTok := f.addUser(h, 1, "root", repo.RoleRoot, 0)
	ownerTok := f.addUser(h, 10, "owner", "teacher", 0)
	otherTok := f.addUser(h, 11, "other", "teacher", 0)
	stuTok := f.addUser(h, 2, "stu", repo.RoleDefault, 0)
	r := newAttachmentEngine(h)
	const path = "/api/problems/7/assets"
	zipBody := testZipBody(t, "string/1.in", "3\n")

	// 登录与权限：未登录 401；无权限 403；edit.own 非属主 403；题目不存在 404
	if code, _ := doMultipart(r, path, "", "file", "a.zip", zipBody); code != http.StatusUnauthorized {
		t.Errorf("未登录应 401，实际 %d", code)
	}
	if code, _ := doMultipart(r, path, stuTok, "file", "a.zip", zipBody); code != http.StatusForbidden {
		t.Errorf("无权限应 403，实际 %d", code)
	}
	if code, _ := doMultipart(r, path, otherTok, "file", "a.zip", zipBody); code != http.StatusForbidden {
		t.Errorf("edit.own 非属主应 403，实际 %d", code)
	}
	if code, _ := doMultipart(r, "/api/problems/99/assets", rootTok, "file", "a.zip", zipBody); code != http.StatusNotFound {
		t.Errorf("题目不存在应 404，实际 %d", code)
	}
	if files, _ := filepath.Glob(filepath.Join(h.cfg.DataDir, "7", "assets", "*")); len(files) != 0 {
		t.Fatalf("被拒的上传不应落盘，得到 %v", files)
	}

	// 内容与名字：非 zip 后缀 / 伪装 zip / 坏名 / 超单文件上限 → 400
	for name, body := range map[string][]byte{
		"a.txt":    zipBody,
		"lie.zip":  []byte("<html>not a zip</html>"),
		"(()).zip": zipBody,
		"big.zip":  make([]byte, repo.AttachmentMaxFileBytes+1),
	} {
		if code, _ := doMultipart(r, path, rootTok, "file", name, body); code != http.StatusBadRequest {
			t.Errorf("%s 应 400，实际 %d", name, code)
		}
	}

	// 属主上传成功：url / 下载文件名 / 字节数；落盘逐字节一致
	code, out := doMultipart(r, path, ownerTok, "file", `C:\tmp\样例 数据.zip`, zipBody)
	if code != http.StatusOK {
		t.Fatalf("属主上传应 200，实际 %d（%v）", code, out)
	}
	data := out["data"].(map[string]any)
	if data["name"] != "样例-数据.zip" || data["size"] != float64(len(zipBody)) {
		t.Fatalf("响应 name/size 不符: %v", data)
	}
	url, _ := data["url"].(string)
	stored := strings.TrimPrefix(url, "/problems/7/assets/")
	if display, ok := repo.AttachmentDisplayName(stored); !ok || display != "样例-数据.zip" {
		t.Fatalf("响应 url 不是附件库内名形态: %q", url)
	}
	got, err := h.provider().Open(7, "assets/"+stored)
	if err != nil {
		t.Fatalf("附件未落盘: %v", err)
	}
	onDisk := readAll(t, got)
	if !bytes.Equal(onDisk, zipBody) {
		t.Fatal("落盘内容与上传不一致")
	}
	// 重复上传幂等：同 url、目录里仍只有一个文件
	if code, out := doMultipart(r, path, ownerTok, "file", "样例 数据.zip", zipBody); code != http.StatusOK || out["data"].(map[string]any)["url"] != url {
		t.Fatalf("重复上传应幂等同 url：状态 %d（%v）", code, out)
	}
	if files, _ := filepath.Glob(filepath.Join(h.cfg.DataDir, "7", "assets", "*")); len(files) != 1 {
		t.Fatalf("重复上传不应新增文件，得到 %v", files)
	}

	// 单题 64MB 额度：占满后新附件 400，同内容重复上传不受影响
	sparse := filepath.Join(h.cfg.DataDir, "7", "assets", hashPart(stored)+".old.zip")
	if err := os.MkdirAll(filepath.Dir(sparse), 0o755); err != nil {
		t.Fatal(err)
	}
	sf, err := os.Create(sparse)
	if err != nil {
		t.Fatal(err)
	}
	if err := sf.Truncate(repo.AttachmentMaxTotalBytes); err != nil {
		t.Fatal(err)
	}
	sf.Close()
	zipB := testZipBody(t, "string/2.in", "4\n")
	if code, _ := doMultipart(r, path, rootTok, "file", "b.zip", zipB); code != http.StatusBadRequest {
		t.Errorf("额度占满应 400，实际 %d", code)
	}
	if code, _ := doMultipart(r, path, rootTok, "file", "样例 数据.zip", zipBody); code != http.StatusOK {
		t.Errorf("同内容重复上传不应被预算挡，实际 %d", code)
	}
}

func hashPart(stored string) string { return strings.SplitN(stored, ".", 2)[0] }

func readAll(t *testing.T, r interface{ Read([]byte) (int, error) }) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
