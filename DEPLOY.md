# Mast Self-host 运维手册

只想在家里尽快跑起来、接到 Pixel Telo，请先看 [`README.md`](README.md)。

本文面向已经熟悉 Linux、容器、DNS、TLS、反向代理或 Vercel 的部署者，说明如何把 Self-host 配成可长期运行的实例。本文不提供反馈、管理、Prometheus 或官方实时查询代理。家庭局域网、二进制和 Docker 仍是传统单进程路径；Vercel 是另一套 Composition Root，使用 PostgreSQL，能力并不完全同形，见第 17 节。

发布页：<https://github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/releases>。仓库里的 `docker-compose.yml` 使用 `latest`，方便家庭用户跟随发布。需要可复现部署时，把镜像标签改成完整版本，例如 `v0.1.5`。

可用镜像（内容相同）：

```text
mystery0/pixel-telo-mast-selfhost:latest
ghcr.io/pixel-tailor-cn/pixel-telo-mast-selfhost:latest
```

二进制附件：

- `mast-selfhost-linux-amd64`
- `mast-selfhost-linux-arm64`
- `mast-selfhost-windows-amd64.exe`

Windows 安装包与家庭局域网最短路径见 README。`docker-compose.yml` 默认使用 `tls.mode=auto`；启动前设置 `MAST_PUBLIC_URL` 为手机能访问的 HTTPS 根 URL。前置反代应改用 `--tls-mode off`，不要把后端端口直接暴露到公网。

## 1. 部署前决策

部署前需要确定：

1. 对外地址使用域名还是公网 IP。
2. TLS 由 Self-host 直接提供，还是由前置入口终止。
3. 启用哪些网页来源（Provider），并确认其条款、访问政策和许可。
4. 数据目录、备份目录和运行账户。
5. 固定使用的镜像或二进制版本。

推荐优先级：

- 有域名和可信证书：使用受公共 CA 信任的域名证书。
- 只能使用公网 IP：申请 SAN 包含该 IP 的可信 IP 证书。
- 私有或测试环境：使用 Self-host 自动生成的自签名证书，并通过配对信息校验 SPKI Pin。

`init` 默认监听 `0.0.0.0:8443`、`tls.mode=auto`。未传 `--public-url` 时：终端里会列出本机网卡地址并可选查询公网 IP；非交互环境会打印候选地址后失败。只想本机访问时加 `--listen 127.0.0.1:8443`。容器内列出的地址通常不是手机能访问的宿主机 IP。前置反代使用 `--tls-mode off --allow-insecure-private-network`。`serve` 仅在监听 `0.0.0.0` / `::` 时于控制台列出已配置 URL 和本机检测到的其它候选地址。

## 2. 网络模型

### 2.1 Self-host 直接提供 TLS

```text
客户端
  |
  | HTTPS
  v
Mast Self-host
```

适用于：

- 使用自动生成的自签名证书。
- 已有可直接挂载的域名或 IP 证书。
- 希望配对命令直接计算 Self-host 证书的 SPKI Pin。

### 2.2 前置入口终止 TLS

```text
客户端
  |
  | HTTPS
  v
前置 TLS 入口
  |
  | 受控私有网络中的 HTTP
  v
Mast Self-host
```

适用于已有统一证书签发、续期和公网入口的环境。此时 Self-host 使用 `tls.mode=off`，但只允许在受控私有网络中使用，后端端口不得直接暴露到公网。

前置入口必须：

- 保留 Authorization Header。
- 保留原始 Host。
- 向后端使用 HTTP。
- 将外部 HTTPS URL 写入 `tls.public_url`。
- 不记录完整请求体、Token 或号码。

此模式下 `pairing` 无法读取前置入口的证书，因此 `spki_pin` 为空。客户端必须依赖系统信任验证证书。

## 3. 数据目录

Self-host 是单进程、单持久化目录服务。数据目录保存：

- `config.yaml`
- Bearer Token
- `runtime.db` 及 WAL/SHM
- Instance ID
- 自动 TLS 证书和私钥
- 可选 baseline 数据
- `logs/mast.log`

建议使用专用目录：

```bash
sudo install -d -m 0700 -o 65532 -g 65532 /srv/mast-selfhost
```

容器镜像使用非 root UID/GID 65532。使用 bind mount 时必须保证该用户可以写入数据目录。

不要把数据目录放到不支持可靠文件锁和共享内存语义的网络文件系统。Runtime SQLite 强制使用 WAL。

## 4. 使用容器部署

```bash
export MAST_IMAGE=mystery0/pixel-telo-mast-selfhost:latest
export MAST_DATA=/srv/mast-selfhost
```

初始化配置：

```bash
docker run --rm \
  -v "${MAST_DATA}:/app/data" \
  "${MAST_IMAGE}" \
  init --dir /app/data \
  --if-missing \
  --listen 0.0.0.0:8443 \
  --public-url https://mast.example.com:8443 \
  --provider-id sogou \
  --provider-id 360 \
  --sync-on-start=false
```

`init` 只生成 `config.yaml`，不生成 Token、Runtime 数据库、证书或 Instance ID，也不会覆盖已有配置。`--public-url` 必须是没有 path、query 或 userinfo 的 HTTPS 根 URL，并与客户端实际访问地址一致。手机访问时不能填 `127.0.0.1`。已有证书时使用 `--tls-mode files`，再编辑 `cert_file` / `key_file`。

启动服务：

```bash
docker run -d \
  --name mast-selfhost \
  --restart unless-stopped \
  -p 8443:8443 \
  -v "${MAST_DATA}:/app/data" \
  "${MAST_IMAGE}" \
  serve --dir /app/data
```

查看日志：

```bash
docker logs --tail 100 mast-selfhost
```

停止服务：

```bash
docker stop mast-selfhost
```

镜像没有 Shell。配置编辑、备份和证书管理应在宿主机数据目录完成。

## 5. 使用二进制部署

为 Self-host 创建专用低权限账户，并准备数据目录：

```bash
sudo useradd --system --home /var/lib/mast-selfhost --shell /usr/sbin/nologin mast-selfhost
sudo install -d -m 0700 -o mast-selfhost -g mast-selfhost /var/lib/mast-selfhost
```

把 Release 中对应架构的二进制放到 PATH，初始化：

```bash
sudo -u mast-selfhost mast-selfhost init \
  --dir /var/lib/mast-selfhost \
  --listen 0.0.0.0:8443 \
  --public-url https://mast.example.com:8443 \
  --provider-id sogou \
  --provider-id 360 \
  --sync-on-start=false
```

检查配置后再启动：

```bash
sudo -u mast-selfhost mast-selfhost serve --dir /var/lib/mast-selfhost
```

生产环境应使用服务管理器负责自动启动、异常重启、SIGTERM 优雅关闭和日志收集。不要以 root 身份长期运行。仓库不提供 systemd 或 Windows Service 示例。

## 6. 完整配置示例

### 6.1 直接使用可信证书

```yaml
server:
  listen: "0.0.0.0:8443"
auth:
  token_file: "/app/data/token"
tls:
  mode: "files"
  public_url: "https://mast.example.com:8443"
  cert_file: "/app/data/tls/fullchain.pem"
  key_file: "/app/data/tls/private.key"
  allow_insecure_private_network: false
storage:
  runtime_path: "/app/data/runtime.db"
baseline:
  enabled: true
  sync_on_start: false
  check_interval: "24h"
query:
  timeout: "2s"
  max_concurrent: 8
rate_limit:
  requests_per_second: 2
  burst: 10
upstream:
  provider_ids:
    - "sogou"
    - "360"
providers:
  sogou:
    min_interval: "500ms"
    max_concurrent: 2
    breaker_timeout: "30s"
  "360":
    min_interval: "500ms"
    max_concurrent: 2
    breaker_timeout: "30s"
log:
  level: "info"
  format: "json"
  rotation:
    max_size_mb: 100
    daily: true
    local_time: true
    compress: true
  retention:
    max_age: "720h"
    max_backups: 30
    max_total_size_mb: 1024
```

YAML 使用严格解码，未知字段会导致启动失败。`query.max_concurrent` 和 `rate_limit.*` 会作用于实例查询限流；`providers.<id>` 只影响对应网页来源的间隔、并发和熔断时间。`query.max_concurrent` 不会改变单个 Provider 的 semaphore。

### 6.2 自动自签名证书

```yaml
server:
  listen: "0.0.0.0:8443"
tls:
  mode: "auto"
  public_url: "https://203.0.113.10:8443"
  cert_file: ""
  key_file: ""
  allow_insecure_private_network: false
```

首次成功启动时会生成证书和私钥。证书有效期为 365 天，SAN 来自 `public_url` 的域名或 IP。

自动模式不会自动续期。证书过期、`public_url` 改变或 SAN 不匹配时，服务会拒绝启动。更换地址前应先停止服务，备份并安全处理旧证书文件。

### 6.3 前置入口终止 TLS

```yaml
server:
  listen: "0.0.0.0:8080"
tls:
  mode: "off"
  public_url: "https://mast.example.com"
  cert_file: ""
  key_file: ""
  allow_insecure_private_network: true
```

`allow_insecure_private_network` 只是显式确认风险，不会自动验证网络是否私有。必须用防火墙和网络策略阻止公网直接访问后端端口。

## 7. 申请域名证书

### 7.1 准备 DNS

为服务创建 A 或 AAAA 记录：

```text
mast.example.com → 服务公网 IP
```

等待公共 DNS 生效后检查：

```bash
dig +short mast.example.com A
dig +short mast.example.com AAAA
```

### 7.2 选择验证方式

常见 ACME 验证方式：

- HTTP-01：签发时公网 80 端口必须能够响应挑战。
- DNS-01：通过 DNS TXT 记录验证，不要求服务开放 80，适合通配符证书。
- TLS-ALPN-01：签发期间需要控制公网 443。

应使用支持自动续期和部署钩子的 ACME 客户端。签发结果至少包括：

- 完整证书链 `fullchain.pem`
- 与证书匹配的私钥 `private.key`

配置 `tls.mode=files` 后，Self-host 会在启动时检查证书有效期，并在设置 `public_url` 时验证 SAN。

### 7.3 自动续期

证书续期后，运行中的进程不会自动重新加载证书。续期钩子必须：

1. 原子替换证书和私钥文件。
2. 保持运行账户可读、其他用户不可读。
3. 重启或滚动重启 Self-host。
4. 验证健康检查和证书有效期。

不要让续期脚本把私钥内容写入标准输出或日志。

## 8. 申请 IP 证书

IP 证书必须在 Subject Alternative Name 中包含精确公网 IP，仅设置 Common Name 不够。

申请前确认 CA 或 ACME 服务明确支持 IP Identifier。不同 CA 对 IP 地址所有权验证、证书有效期和自动续期有不同限制。不能用域名证书代替 IP SAN 证书。

签发后检查：

```bash
openssl x509 -in fullchain.pem -noout -dates -ext subjectAltName
```

预期 SAN 包含：

```text
IP Address:203.0.113.10
```

直接由 Self-host 提供 IP TLS 时：

```yaml
tls:
  mode: "files"
  public_url: "https://203.0.113.10:8443"
  cert_file: "/app/data/tls/fullchain.pem"
  key_file: "/app/data/tls/private.key"
```

若前置入口管理 IP 证书，Self-host 使用 `tls.mode=off`，并把 `public_url` 写成客户端实际访问的 HTTPS IP URL。

## 9. Provider 与容量

`upstream.provider_ids` 决定允许查询的来源及默认优先级。列表顺序就是优先级顺序。当前可注册 ID 是 `sogou` 和 `360`。未知 ID 会阻止启动。

`providers` 下的参数含义：

- `min_interval`：同一来源两次实际请求开始的最小间隔。
- `max_concurrent`：同一来源最大并发。
- `breaker_timeout`：连续失败达到阈值后的熔断时间。连续失败阈值是代码常量 3，不能通过 YAML 修改。
- `proxy_url`：可选的固定 HTTP/HTTPS 代理，例如 `http://127.0.0.1:8080`，仅作用于对应 Provider。支持 URL 用户名密码，不支持 SOCKS、轮换或自动重试。保持 TLS 校验，连接代理也计入默认 2 秒超时；未配置时默认直连，`HTTPS_PROXY` 等通用环境变量不会生效。

搜狗返回验证码、403/429 或已知验证码重定向时会立即冷却：有有效 `Retry-After` 时遵守该值，否则 30 秒。未识别页面或号码不匹配返回上游不可用，不会返回非骚扰。可按实际访问量调低并发并设置 `min_interval`，但等待仍计入总超时；固定代理不保证能消除反爬。代理凭据按秘密管理，不提交到 Git。

未配置时默认并发 1、最小间隔 0、熔断 30 秒。提高实例限流不代表上游允许同等请求速率。公开服务应从保守参数开始，根据 429、Retry-After、超时和上游政策逐步调整。

默认查询总超时为 2 秒，最大允许配置为 10 秒。不要为了掩盖上游不稳定而盲目提高超时。

## 10. 首次启动与配对

`serve` 启动成功后，若 `tls.public_url` 是可访问的 HTTPS 根 URL，会在控制台打印限时 5 分钟的配对页 `public_url/p/<随机串>`。票据只保存在进程内存，不写数据库。过期后使用 `pairing`/`pair` 查看明文，或重启服务生成新链接。配对页不需要 Bearer Token，也不应反向代理到公网长期暴露。

启动后检查公开首页和健康检查：

```bash
# 自签名证书加 -k；可信证书可去掉 -k
curl -k --fail --show-error https://mast.example.com:8443/
curl -k --fail --show-error https://mast.example.com:8443/api/health
```

首页是静态状态页，不展示 Token、Instance ID 或 Commit。健康检查返回 `{"status":"ok"}`。这两条路由不需要 Bearer Token。

启动日志会打印 `public_url/p/<随机串>` 配对页，5 分钟有效，票据只在内存。过期后可用 `pairing`（别名 `pair`）查看明文：

```bash
docker run --rm \
  -v "${MAST_DATA}:/app/data" \
  "${MAST_IMAGE}" \
  pairing --dir /app/data
```

二进制部署：

```bash
mast-selfhost pairing --dir /var/lib/mast-selfhost
```

配对页二维码与可粘贴文本为：

```json
{"url":"<public-url>","token":"<token>","spki_pin":"sha256/<base64>"}
```

该输出必须按密码处理，不得进入日志、工单或公开剪贴板历史。`tls.mode=off` 时 `spki_pin` 为空。

## 11. 接口验证

公开接口：

```bash
curl -k --fail --show-error https://mast.example.com:8443/api/health
```

鉴权接口：

```bash
read -rsp "Token: " MAST_TOKEN
echo

curl -k --fail --show-error \
  -H "Authorization: Bearer ${MAST_TOKEN}" \
  https://mast.example.com:8443/api/selfhost/v1/info

curl -k --fail --show-error \
  -H "Authorization: Bearer ${MAST_TOKEN}" \
  https://mast.example.com:8443/api/v2/sources
```

验证查询时使用合法测试号码，不要把完整号码或响应写入共享日志：

```bash
read -rp "Test phone number: " TEST_NUMBER

curl -k --fail --show-error \
  -H "Authorization: Bearer ${MAST_TOKEN}" \
  -H "Content-Type: application/json" \
  --data "{\"number\":\"${TEST_NUMBER}\",\"sources\":[\"360\",\"sogou\"]}" \
  https://mast.example.com:8443/api/v2/query
```

除公开首页 `GET /` 和 `GET /api/health` 外，所有接口都必须携带 Bearer Token。查询接口另外受实例限流，支持 3–20 位规范化号码（含 `95588`、`10086` 等特服短号）。当 `baseline.enabled=true` 时，`/api/selfhost/v1/info` 的 `capabilities` 会额外声明 `"baseline"`，并在 `/api/v2/query` 中优先返回 baseline 内的 `pixel_text_hub` 机构身份（`is_spam=false`）后再执行缓存与上游查询。

## 12. 防火墙与安全加固

- 直接 TLS 模式只开放实际 HTTPS 监听端口。
- 前置 TLS 模式只允许可信入口访问后端 HTTP 端口。
- 限制数据目录权限，特别是 Token 和私钥。
- 内置访问日志只记录方法、路由模板、状态码、耗时和 Request ID；Provider 诊断日志只记录 source、错误分类和耗时。两者均不记录完整 URL、Header、请求体、号码或上游响应正文。
- 不把 Token、私钥、数据库或证书提交到 Git。
- 不提供反馈、管理、离线生成、清理或 `/metrics` 路由。
- 不配置到官方 Mast 实时查询接口的失败回退。
- 定期检查 Provider 条款、访问策略和实际限流响应。

## 13. 配置变更

配置使用严格 YAML 解码，未知字段会导致启动失败。修改后先停止服务并备份配置，再重启验证。

以下变更需要特别处理：

- `public_url` 改变：检查证书 SAN。
- 自动 TLS 地址改变：旧证书不会自动重签。
- Provider 列表改变：同步检查 `providers` 参数。
- 数据目录改变：必须同时迁移 Token、Runtime DB 和其他运行文件。
- 前置 TLS 与直接 TLS 切换：同步修改监听端口、防火墙和客户端 URL。

## 14. 升级

升级前：

1. 阅读目标版本发布说明。
2. 备份完整数据目录。
3. 固定目标版本 Tag 或校验过的摘要。
4. 保留旧镜像或二进制以便回滚。

容器升级示例：

```bash
docker pull mystery0/pixel-telo-mast-selfhost:<VERSION>
docker stop mast-selfhost
docker rm mast-selfhost

docker run -d \
  --name mast-selfhost \
  --restart unless-stopped \
  -p 8443:8443 \
  -v "${MAST_DATA}:/app/data" \
  mystery0/pixel-telo-mast-selfhost:<VERSION> \
  serve --dir /app/data
```

升级后验证：

- 健康检查。
- info 中的版本和 API Version。
- sources 列表。
- 一次受控查询。
- Instance ID 未意外变化。
- Token 仍然有效。

## 15. 备份与恢复

Runtime 使用 SQLite WAL。不要在持续写入时只复制 `runtime.db`。

一致备份流程：

1. 停止 Self-host。
2. 确认进程已经退出。
3. 备份整个数据目录。
4. 加密保存备份并限制访问。
5. 重新启动服务。
6. 验证健康、Instance ID 和鉴权接口。

```bash
docker stop mast-selfhost
tar -C /srv -czf mast-selfhost-backup.tar.gz mast-selfhost
docker start mast-selfhost
```

备份包含 Token 和可能存在的 TLS 私钥，应按高敏感秘密管理。

恢复时：

1. 停止服务。
2. 恢复完整数据目录和权限。
3. 确认配置中的绝对路径仍然有效。
4. 启动服务。
5. 验证 Instance ID、Token、证书和查询。

## 16. 常见故障

### 16.1 启动前退出

常见原因：

- `config.yaml` 不存在或包含未知字段。
- 未配置任何 Provider。
- 非 Loopback 明文监听未显式允许，且 `tls.mode=off`。
- Token 文件存在但内容无效。
- 证书过期、私钥不匹配或 SAN 与 `public_url` 不符。
- 数据目录不可写。
- `baseline.sync_on_start=true` 时官方同步失败。

### 16.2 健康正常但返回 401

- 使用了错误实例的 Token。
- Token 前后包含额外字符。
- 前置入口移除了 Authorization Header。

### 16.3 返回 429

可能来自实例限流或 Provider 限流。检查 Retry-After，并降低调用速率。不要用自动重试形成请求风暴。

### 16.4 返回 503 或 504

- 503：Provider 不可用、解析失败或没有可靠结果。
- 504：查询超过总超时。

检查同一 Request ID 附近的结构化日志：`provider query failed` 会给出 `provider`、`error_type` 和 `latency_ms`；`query failed` 会给出最终 HTTP 状态和错误分类。日志不会包含完整号码或上游响应正文。`error_type` 可能为 `rate_limited`、`timeout`、`upstream_unavailable`、`parse_error` 或 `canceled`。

失败时不得自动把号码发送到官方 Mast 实时查询接口。

### 16.5 pairing URL 不正确

显式设置 `tls.public_url`。前置 TLS 模式必须填写客户端实际访问的 HTTPS 根 URL，不能使用后端 HTTP 地址。家庭局域网必须填电脑的局域网 IP 或可解析域名，不能填 `127.0.0.1`。

### 16.6 Vercel 启动失败或 Pixel Telo 连不上

- 三个环境变量缺一不可：`DATABASE_URL`、`MAST_TOKEN`、`MAST_PROVIDER_IDS`。Token 去掉首尾空白后必须至少 32 字节；Provider 列表不能为空，也没有预选值。
- 未知 Provider ID 会在组装 Dispatcher 时阻止启动。
- Vercel 没有配对页，`/p/:code` 返回 404。在 Pixel Telo 中手工填写 `https://<deployment>.vercel.app` 和同一个 `MAST_TOKEN`。
- 限流、查询并发和 Provider 熔断只在单个 Go 进程内有效，不能当成全平台配额。

## 17. 部署到 Vercel

Vercel 模式使用独立入口 `cmd/api` 和 `internal/app.BuildVercel`，不调用传统 `App.Start`。它复用现有 Gin Router、Query Service 和 Provider，但用 PostgreSQL 保存 Runtime，并由平台终止 HTTPS。

不要把 Vercel 部署理解成「把家里的 SQLite 目录搬上云」。首版明确禁用：

- 官方 baseline 下载与 Overlay；
- 配对页和 `spki_pairing`；
- 本地 TLS、Token 文件和 `config.yaml`；
- 跨 Vercel 实例的全局限流或 Provider 调度。

仓库根目录的 [`vercel.json`](vercel.json) 明确设置 `"framework": "go"`，并通过 `buildCommand` 调用 `scripts/vercel-build.sh`，且**不包含路径 rewrite**。构建脚本编译 `cmd/api/main.go`，应用监听平台注入的 `PORT`。不要为 `/` 或 `/api/*` 再加 catch-all rewrite。

构建脚本优先使用 `VERCEL_GIT_COMMIT_SHA`，补全当前仓库历史并读取官方仓库的 Release tags，然后通过 ldflags 注入版本和完整 Commit。提交正好位于 `v0.2.0` 时版本为 `0.2.0`；位于该 Tag 之后时为 `0.2.0-dev+<短 Commit>`；无法找到可追溯 Release 时为 `dev+<短 Commit>`。版本解析或 Tag 获取不发生在运行时，不会增加冷启动外部依赖。

### 17.1 Fork 后导入 Vercel（推荐）

Vercel Deploy Button 会把源仓库复制为独立仓库，不会保留 GitHub Fork 关系。长期运行的实例推荐使用以下四步：

1. 打开 <https://github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/fork>，把官方仓库 Fork 到自己的 GitHub 账号。
2. 在 Vercel 选择 **Add New → Project**，导入刚创建的 Fork。只填写 `MAST_TOKEN` 和 `MAST_PROVIDER_IDS`，然后部署。若仓库未显示，检查 Vercel GitHub App 是否有权访问该 Fork。
3. 第一次部署后服务还不能使用。Vercel 可能显示 deployment 已完成，但应用缺少 `DATABASE_URL`。打开 <https://vercel.com/marketplace/neon>，点击 **Install**，连接该 Vercel 项目并选择 **Free** 套餐。
4. 回到项目的 **Deployments** 页面，对刚才的 deployment 点击 **Redeploy**。

Neon 会自动注入 `DATABASE_URL`，仓库配置会自动选择 Go Framework，应用会自动执行 migration，构建脚本会自动注入版本和 Commit。用户只需要手工提供：

- `MAST_TOKEN`：去空白后至少 32 字节，可用 `openssl rand -hex 32` 生成。
- `MAST_PROVIDER_IDS`：填写 `sogou`、`360` 或 `sogou,360`；启用前请自行确认第三方条款。
- Neon 套餐：必须确认显示 **Free**，本文不要求也不建议开通付费套餐。

不要在截图、终端记录或工单中展示环境变量值。Preview deployment 可能启用 Deployment Protection，Pixel Telo 无法完成 Vercel 登录；实际接入应使用可公开访问的 HTTPS deployment，或按 Vercel 安全策略配置适合客户端的访问方式。

升级时，在自己 Fork 的 GitHub 页面点击 **Sync fork → Update branch**。Vercel 会自动部署新版本，并继续使用现有环境变量和 Neon 数据库。若 GitHub 报告存在冲突，应先人工检查自己的修改，不要强制覆盖部署配置。

### 17.2 其他手工部署方式

也可以导入独立复制的仓库，或创建、连接任意 PostgreSQL。项目必须选择 Go Framework Preset，并设置下一节列出的三个变量。Neon 只是推荐路径，不是运行时依赖；应用只要求兼容 PostgreSQL 的 `DATABASE_URL`。独立仓库不会显示 GitHub 的 **Sync fork**，升级时需要手工添加上游 remote 并合并官方 `main`。

### 17.3 必填环境变量

| 变量 | 规则 |
| --- | --- |
| `DATABASE_URL` | PostgreSQL 连接串，去空白后不能为空。生产环境不要关闭 TLS 校验，也不要把完整 URL 写入日志。 |
| `MAST_TOKEN` | 与 Token 文件相同的规则：去首尾空白后至少 32 字节。不自动生成，不写入日志或响应。 |
| `MAST_PROVIDER_IDS` | 逗号分隔的 Provider ID。拆分后 trim、去空、按首次出现顺序去重，最终列表必须非空。没有默认值。 |
| `MAST_SOGOU_PROXY_URL` | 可选。搜狗固定 HTTP/HTTPS 根代理 URL，如 `http://proxy.example:8080`；不填写则直连。 |
| `MAST_360_PROXY_URL` | 可选。360 固定代理 URL；规则同上。 |

这两个代理变量不会隐式启用 Provider。Vercel 的并发限制、请求间隔和反爬冷却属于单实例内存状态，多个函数实例不会共享冷却。配置代理后仍需用有效号码卡片成功率判断效果，不能只看 HTTP 200。

当前可注册 ID 仍是 `sogou` 和 `360`。未知 ID 会阻止初始化。Deploy 时不要预填任何 Provider；启用前请自行评估第三方条款、访问政策和许可。

生成 Token 示例：

```bash
openssl rand -hex 32
```

### 17.4 PostgreSQL

需要可从 Vercel 函数网络访问的 PostgreSQL。应用在启动时打开连接池、执行嵌入 migration，并在 `runtime_metadata` 中创建或读取稳定 Instance ID。

当前连接池固定为最多 2 个打开连接、1 个空闲连接。多个实例并发启动时，migration 使用 PostgreSQL advisory lock，只允许一个实例执行未应用版本。已发布 migration 不会被修改。

Runtime 只保存骚扰查询缓存和实例元数据，不保存非骚扰结果，也不设置 TTL。

### 17.5 固定运行参数

Vercel 首版不读取 YAML，下列值写在 Composition Root 中：

| 项 | 值 |
| --- | --- |
| Provider 查询超时 | 2s |
| 同步缓存写入超时 | 500ms |
| 查询并发 | 4 |
| 实例限流 | 1 req/s，burst 5 |
| capabilities | 仅 `query_v2` |
| pairing / baseline / 本地 TLS | 禁用 |
| 日志 | stdout JSON `slog` |

查询得到骚扰结果后，会在 HTTP 返回前同步写入 PostgreSQL，最多再等 500ms。写入失败或超时仍返回有效 Provider 结果，不会启动异步 writer。

### 17.6 HTTPS 与 Pixel Telo

公网 HTTPS 由 Vercel 管理。应用不计算平台证书的 SPKI，也不提供配对页。把 Pixel Telo 的服务地址设为部署的 HTTPS 根 URL，例如 `https://<project>.vercel.app`，Token 填同一个 `MAST_TOKEN`。

验证：

```bash
curl --fail --show-error https://<project>.vercel.app/api/health

curl --fail --show-error \
  -H "Authorization: Bearer ${MAST_TOKEN}" \
  https://<project>.vercel.app/api/selfhost/v1/info

curl --fail --show-error \
  -H "Authorization: Bearer ${MAST_TOKEN}" \
  https://<project>.vercel.app/api/v2/sources
```

info 的 `capabilities` 必须只有 `query_v2`。`/p/test`、`/api/v1/query` 和 `/metrics` 应为 404。

### 17.7 单实例限制

Vercel 可以水平扩容。Token Bucket、查询并发、Provider semaphore、最小间隔和 Circuit Breaker 都只存在于单个 Go 进程内存中，不是跨实例的全局约束。首版面向个人或家庭小规模使用，不引入 Redis 或分布式限流。

### 17.8 不要做的事

- 不要把 `DATABASE_URL` 或 `MAST_TOKEN` 提交到 Git、Issue 或构建日志。
- 不要指望失败查询自动回退到官方 Mast。
- 不要把 Vercel 临时文件系统当成 Runtime。
- 不要为了「和家里一样」去打开 pairing 或 baseline；当前代码路径未提供这两项。
