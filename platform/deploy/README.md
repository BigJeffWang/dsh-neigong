# 部署 dsh-neigong

dsh-neigong 是一个文件：前端嵌在 Go 二进制里，同一个端口提供界面、接口（`/api`、`/v1`）、npm 源（`/npm/`）与 DSH 插件索引（`/index/dsh-index.json`）。只依赖一个 PostgreSQL 数据库和一个数据目录（npm 包的 tarball）。

## 快速在线部署（预构建 GHCR 镜像，30 秒启动）

无需克隆仓库或本地编译，直接从 [GitHub Releases](https://github.com/neigong-ai/dsh-neigong/releases/latest) 拉取独立部署包（自动拉取 `ghcr.io/vibeinging/dsh-neigong` 多架构镜像，支持 `linux/amd64` 与 `linux/arm64`）：

```bash
curl -fsSL https://github.com/neigong-ai/dsh-neigong/releases/latest/download/dsh-neigong-deploy-compose.tar.gz | tar xz
cd dsh-neigong-deploy
./install.sh pg        # dsh-neigong + PostgreSQL 容器（默认）
```

## 用离线安装包（推荐给纯断网试点客户）

安装包 `dsh-neigong-<版本>-linux-<amd64|arm64>.tar.gz` 里有 dsh-neigong 与数据库的镜像、compose 文件、安装脚本、静态二进制与 systemd 单元。目标机器只需要 docker 与 docker compose v2，不需要外网。

```bash
tar xzf dsh-neigong-v0.1.0-linux-amd64.tar.gz && cd dsh-neigong-v0.1.0-linux-amd64
sha256sum -c SHA256SUMS

./install.sh pg        # dsh-neigong + PostgreSQL 容器（默认）
./install.sh external  # 只起 dsh-neigong，连接已有数据库：先在 .env 里填 DSH_NEIGONG_DSN
```

第一次执行会生成 `.env`（主密钥 `DSH_NEIGONG_SECRET_KEY`、初始管理员密码），并打印管理员密码。**`.env` 要和数据库一起备份**：主密钥丢了，已存的上游模型 key 就解不开了。

升级：解压新版本的安装包，把旧目录里的 `.env` 拷过去，再执行一次 `./install.sh`（会载入新镜像、重建 dsh-neigong 容器，数据在 docker 卷里不受影响）。**必须带 `.env`**：若缺少 `.env` 且主机上已存在 `dsh-neigong` 容器或数据卷，`install.sh` 会拒绝执行，避免新生成主密钥接管旧数据卷（确需全新覆盖可设 `DSH_NEIGONG_FORCE_INSTALL=1`）。

### 正式环境的数据库

compose 里的 PostgreSQL 容器适用于测试、试点与小规模部署。正式环境请独立部署 PostgreSQL 13+（推荐 17），建好库与账号后 `./install.sh external`，DSN 形如：

```
DSH_NEIGONG_DSN='postgres://dsh_ent:password@pg-host:5432/dsh_ent?sslmode=disable'
```

库不存在时 dsh-neigong 会尝试创建；没有建库权限时先手工 `CREATE DATABASE dsh_ent`。

> 数据中台（`DSH_NEIGONG_DATA_DSN` / `DSH_NEIGONG_DATA_READ_DSN`）已移除：企业数据能力统一改走「企业连接」（外部 MCP / OpenAPI 服务），协议与配置见 [../docs/plugins.md](../docs/plugins.md)。升级到新版后可手动删除残留的 `<主库名>_data` 库与 `<库名>_reader` 账号。

### HTTPS 与访问地址

dsh-neigong 本身只提供 HTTP，放在企业的反向代理 / 负载均衡后面终止 TLS。代理后面需要：

- `.env` 里设 `DSH_NEIGONG_PUBLIC_URL=https://ent.example.internal`（npm 的 tarball 下载地址按它生成），`DSH_NEIGONG_COOKIE_SECURE=true`；
- 或者让代理传 `X-Forwarded-Proto` 与 `X-Forwarded-Host`。
- 允许较大的请求体（npm publish 与离线包导入，至少 200 MB），并关闭对 `/api/admin/upstream/import` 的读超时或调大。

## 不用 docker

```bash
install -m 755 dsh-neigong /usr/local/bin/dsh-neigong
useradd --system --home /var/lib/dsh-neigong --create-home dsh-neigong
install -d -m 700 /etc/dsh-neigong
install -m 600 systemd/dsh-neigong.env.example /etc/dsh-neigong/dsh-neigong.env   # 编辑：DSN、主密钥、管理员密码
cp systemd/dsh-neigong.service /etc/systemd/system/
systemctl enable --now dsh-neigong
```

## 自己打安装包

在 `platform/` 目录下执行（需要能上网，并已安装 Docker 含 buildx、Go 与 Node）：

```bash
make bundle VERSION=v0.1.0 ARCH=amd64     # 或 ARCH=arm64（鲲鹏等）
WITH_DB="" make bundle VERSION=v0.1.0     # 不带 PostgreSQL 镜像（external 模式），包小一些
```

产物在 `platform/deploy/out/`。

## 开发环境直接用 compose

从仓库根目录进入 `platform/deploy/`（或直接在本目录执行）：

```bash
cd platform/deploy
cat > .env <<'EOF'
DSH_NEIGONG_SECRET_KEY=<openssl rand -base64 32 的输出>
DSH_NEIGONG_BOOTSTRAP_ADMIN=admin
DSH_NEIGONG_BOOTSTRAP_ADMIN_PASSWORD=dev-admin-password-1
POSTGRES_USER=dsh_ent
POSTGRES_PASSWORD=devdb
EOF
docker build -t dsh-neigong:latest ..
docker compose -f compose.yml -f compose.pg.yml up -d
```
