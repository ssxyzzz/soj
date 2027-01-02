# 前端产物由宿主机构建（web-building.sh → web/dist），经 compose additional_contexts
# 以 "web" 名义传入；web/.dockerignore 只放行 dist/。镜像构建不含前端工具链，
# 因此直接 docker compose build 前必须已有 web/dist（make up 会自动先构建）。

# 后端构建阶段：前端产物嵌入二进制
# 基础镜像钉到补丁号（v0.104）：标准库安全修复跟补丁版本走，镜像内 GOTOOLCHAIN=local 不会自动
# 升级——低于 go.mod 的 toolchain 行会直接构建失败。与 go.mod 的 toolchain、scripts/toolchain.sh
# 的 GO_VERSION 三处同版，升级三处同改。
FROM golang:1.26.11-alpine AS build
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
# 构建版本（v0.28 发版可追溯）：compose 构建时经 build args 注入 git describe，
# 与 web-building.sh 热替换二进制同源；默认 dev（裸 docker compose build 场景）
ARG SOJ_VERSION=dev
WORKDIR /src

# 缓存挂载（A）：模块与编译缓存在多次构建间持久——嵌入前端变化导致的必然重编译
# 只补编受影响包，25s 冷编译变秒级
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=web ./dist ./internal/webui/dist
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X soj/internal/server.Version=${SOJ_VERSION}" -o /out/soj ./cmd/soj

# 运行阶段
FROM alpine:3.21
# 国内网络加速：apk 源换阿里云镜像（sandbox 镜像对 Debian 源做了同样处理），官方 CDN 会连接假死；
# 清华源在部分网络 403（2026-10-31 迁移实测：tuna 403、aliyun 秒通），统一走 aliyun
RUN sed -i 's|dl-cdn.alpinelinux.org|mirrors.aliyun.com|g' /etc/apk/repositories
# mongodb-tools 提供 mongodump（备份模块经 PATH 调用）；ca-certs 供外连，tzdata 时区
RUN apk add --no-cache ca-certificates tzdata mongodb-tools nodejs opus-tools
COPY voice /app/voice
RUN cd /app/voice && sha256sum -c SHA256SUMS && opusenc --version && node worker.mjs </dev/null
COPY --from=build /out/soj /app/soj
ENTRYPOINT ["/app/soj"]
