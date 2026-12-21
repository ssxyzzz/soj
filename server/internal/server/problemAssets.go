package server

// 题面资产公开路由（v0.31）：GET /problems/:id/assets/:file——文件名按生成形状
// 强校验（纵深防御同 ServeUpload：同函数正则 + fs.ReadFile 的 os.DirFS 根内读取，
// io/fs 语义天然拒绝 .. 与绝对路径）；可见性跟随题面（隐藏题对无「题库全量可见」
// 者 404、未发布赛事隐藏期 404，与 GetProblem 同口径——不泄露存在性）；
// 内容寻址名恒定 → immutable 缓存。
//
// 题面附件（zip，v0.104.11）：同一个空间、同一条路由——库内名 `<hex32>.<原名>.zip`
// 的按附件下发（attachment + 还原成原名的下载文件名）；上传入口 POST /api/problems/:id/assets
// 与改题面同权限。

import (
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

// assetFileRE 图片资产文件名形状全匹配：内容寻址 hex32 + 白名单后缀（svg 明确不收——
// XSS 载体）。与 repo.ValidAssetName 同形；读取侧用本文件正则保证校验与使用同函数可见。
// 附件名形状在 repo.AttachmentDisplayName（与落库同一处正则）。
var assetFileRE = regexp.MustCompile(`^([0-9a-f]{32})\.(png|jpe?g|gif|webp)$`)

// assetViewDenied 资产可见性判定（与 GetProblem 的 404 条款同口径，纯函数供单测）：
// 隐藏题 ∨ 未发布赛事隐藏期，对非特权视角一律拒绝。problemViewDenied（problem.go）以它为底，
// 供按题号进来的其余读入口复用。
func assetViewDenied(hidden, privileged bool, lk *contestLock) bool {
	if privileged {
		return false
	}
	if hidden {
		return true
	}
	return lk != nil && lk.Phase != "running"
}

// ServeProblemAsset GET /problems/:id/assets/:file：题面图 / 题面附件随题面公开（游客可看公开题）。
func (h *Handlers) ServeProblemAsset(c *gin.Context) {
	id, okID := parseID(c, "id")
	name := c.Param("file")
	display, isAttachment := repo.AttachmentDisplayName(name)
	if !okID || (!isAttachment && !assetFileRE.MatchString(name)) {
		c.String(http.StatusNotFound, "asset not found")
		return
	}
	ctype := "application/zip"
	if !isAttachment {
		ext := filepath.Ext(name) // 后缀已被正则钉为小写白名单
		imgType, okExt := imageExts[ext]
		if !okExt {
			c.String(http.StatusNotFound, "asset not found")
			return
		}
		ctype = imgType
	}
	ctx := c.Request.Context()
	// 瘦读：资产判定只要 hidden/duplicate 标记（GetProblemMeta 已排除题面两大字段）
	p, err := h.repo.GetProblemMeta(ctx, id)
	if repo.IsNotFound(err) {
		c.String(http.StatusNotFound, "题目不存在")
		return
	}
	if err != nil {
		c.String(http.StatusInternalServerError, "读取题目失败")
		return
	}
	uid, _, role, logged := currentUser(c)
	privileged := logged && hasPerm(c, repo.PermProblemViewAll)
	lockMap, err := h.loadLockMap(ctx, uid, role)
	if err != nil {
		c.String(http.StatusInternalServerError, "读取比赛状态失败")
		return
	}
	if assetViewDenied(p.Hidden || p.Duplicate, privileged, lockMap[id]) {
		c.String(http.StatusNotFound, "题目不存在")
		return
	}
	// 与 ServeUpload 同款读取形态：os.DirFS 钉死在 <卷>/<题号>/assets 内，文件名已过
	// 形状正则（无分隔符/../的表达空间），io/fs.ReadFile 二次拒绝非法路径
	root := os.DirFS(filepath.Join(h.cfg.DataDir, strconv.FormatInt(id, 10), "assets"))
	data, err := fs.ReadFile(root, name)
	if err != nil {
		c.String(http.StatusNotFound, "asset not found")
		return
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	if isAttachment {
		// 下载文件名还原成原名（中文走 RFC 5987）；nosniff 钉死内容类型
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": display}))
		c.Header("X-Content-Type-Options", "nosniff")
	}
	c.Data(http.StatusOK, ctype, data)
}

// maxAttachmentRequest 附件上传请求体上限（文件 32MB + multipart 余量）。
const maxAttachmentRequest = repo.AttachmentMaxFileBytes + 2<<20

// UploadProblemAttachment POST /api/problems/:id/assets：编辑页上传题面附件（zip），
// 落本题资产空间，返回站内 URL 供题面引用。权限与改题面同口径（problemEditable）；
// 原名清洗 / zip 内容校验 / 单题附件预算在 repo.SaveAttachment。
func (h *Handlers) UploadProblemAttachment(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	p, err := h.repo.GetProblemMeta(c.Request.Context(), id)
	if respondRepoErr(c, err, "题目不存在", "读取题目失败") {
		return
	}
	if !h.problemEditable(c, p) {
		fail(c, http.StatusForbidden, "需要「编辑任意题目」权限，或仅编辑自己导入的题目")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAttachmentRequest)
	fh, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "请上传附件文件（zip，单个不超过 32MB）")
		return
	}
	if !strings.EqualFold(filepath.Ext(fh.Filename), ".zip") {
		fail(c, http.StatusBadRequest, "附件须为 zip 文件")
		return
	}
	if fh.Size > repo.AttachmentMaxFileBytes {
		fail(c, http.StatusBadRequest, "附件过大（单个上限 32MB）")
		return
	}
	f, err := fh.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "读取附件失败")
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, repo.AttachmentMaxFileBytes+1))
	f.Close()
	if err != nil {
		fail(c, http.StatusBadRequest, "读取附件失败")
		return
	}
	if int64(len(data)) > repo.AttachmentMaxFileBytes {
		fail(c, http.StatusBadRequest, "附件过大（单个上限 32MB）")
		return
	}
	name, err := repo.SaveAttachment(h.cfg.DataDir, h.provider(), id, fh.Filename, data)
	if err != nil {
		switch {
		case errors.Is(err, repo.ErrAttachmentName):
			fail(c, http.StatusBadRequest, "附件文件名不合法（需含字母 / 数字 / 汉字）")
		case errors.Is(err, repo.ErrAttachmentType):
			fail(c, http.StatusBadRequest, "附件不是有效的 zip 文件")
		case errors.Is(err, repo.ErrAttachmentTooBig):
			fail(c, http.StatusBadRequest, "附件过大（单个上限 32MB）")
		case errors.Is(err, repo.ErrAttachmentQuota):
			fail(c, http.StatusBadRequest, "本题附件总量将超过 64MB 上限")
		default:
			fail(c, http.StatusInternalServerError, "保存附件失败")
		}
		return
	}
	display, _ := repo.AttachmentDisplayName(name)
	ok(c, gin.H{"url": repo.AssetSiteURL(id, name), "name": display, "size": len(data)})
}
