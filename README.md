<div align="center">

# ⚡ Outlook Graph 批量邮箱管理与邮件获取系统
### (Go 自托管单文件 & Docker 版 / Go Edition)

> **单文件纯静态二进制 · 多架构 Docker 镜像 · SQLite / MySQL 5.7+ / PostgreSQL · SSE 流式批量同步 · 远端一键/批量已读删除**
>
> 基于 **Go (Gin + GORM) + Vue 3 (内嵌 `embed.FS`)** 的极简一体化自托管架构，零 CGO、零外部运行依赖。
> 开箱支持多用户权限隔离、原生防穷举图形验证码、微软 Graph `$batch` 双箱合并增量拉取、滚动 Refresh Token 自动写回，以及一键/批量已读删除与远端同步。

[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Gin](https://img.shields.io/badge/Gin-Web%20Framework-008ECF)](https://gin-gonic.com/)
[![GORM](https://img.shields.io/badge/GORM-SQLite%20%7C%20MySQL%20%7C%20Postgres-336791)](https://gorm.io/)
[![Docker](https://img.shields.io/badge/Docker-amd64%20%7C%20arm64-2496ED?logo=docker&logoColor=white)](https://github.com/jbtt-2025/cf_outlook/pkgs/container/cf_outlook)
[![Vue 3](https://img.shields.io/badge/Vue-3.5-4FC08D?logo=vuedotjs&logoColor=white)](https://vuejs.org/)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)

> ☁️ **分支说明**：
> - 当前分支 **`go_version`**：Go 自托管单文件 & Docker 版（Release Tag：`go-v*`，无免费额度与 CPU 时间片限制，适合 VPS / NAS / 内网长期挂机）。
> - **`main` 分支**：[Cloudflare Pages + D1 边缘无服务器版](https://github.com/jbtt-2025/cf_outlook/tree/main)（Release Tag：`v*`，零服务器费用）。

</div>

---

## 📖 目录

- [✨ 核心功能特性](#-核心功能特性)
- [🐳 方式一：Docker Compose 一键部署（推荐）](#-方式一docker-compose-一键部署推荐)
- [🐋 方式二：Docker 单命令极速启动](#-方式二docker-单命令极速启动)
- [📦 方式三：预编译单文件二进制部署（免 Docker）](#-方式三预编译单文件二进制部署免-docker)
- [⚙️ 环境变量与多数据库配置指南](#️-环境变量与多数据库配置指南)
- [🛠️ 本地开发与源码编译](#️-本地开发与源码编译)
- [🔌 核心 API 接口一览](#-核心-api-接口一览)
- [📁 代码库目录结构](#-代码库目录结构)
- [🔒 隐私与安全性说明](#-隐私与安全性说明)
- [📄 开源协议](#-开源协议)

---

## ✨ 核心功能特性

### 1. 🚀 一体化单文件与超轻量多架构容器
- **前后端合一单文件**：前端 Vue 3 静态产物通过 `//go:embed dist/*` 编译内嵌进单个 Go 可执行文件，无需单独部署 Nginx 或 Node.js。
- **纯静态零 CGO (`CGO_ENABLED=0`)**：基于纯 Go SQLite 驱动 (`glebarez/sqlite`)，提供 `linux/amd64`、`linux/arm64`、`windows/amd64`、`darwin/amd64`、`darwin/arm64` 预编译包，Docker 运行镜像仅 **~20 MB**。
- **三数据库无缝切换**：开箱支持 **SQLite (默认 WAL 模式)**、**MySQL 5.7 / 8.0**（`DefaultStringSize: 191` 完美兼容 MySQL 5.7 索引限制）与 **PostgreSQL**，启动自动执行 `AutoMigrate` 建表与迁移。

### 2. ⚡ 高性能增量同步与低开销架构
- **SSE 流式批量同步 (`POST /api/accounts/sync-stream`)**：按批次流式并发拉取账号，单号完成后立即推送至前端实时刷新进度与验证码。
- **Microsoft Graph `$batch` 双箱合并**：单次请求内合并拉取收件箱 (`inbox`) 与垃圾箱 (`junkemail`)，配合 `last_email_received_at` 时间水位线增量拉取 (`$filter=receivedDateTime gt ...`)，无新邮件零冗余写入。
- **Access Token 内存复用**：1 小时有效期内复用缓存 Access Token（401 自动失效重刷），大幅减少 OAuth Refresh 请求与触发微软 429 限流概率。
- **首屏单请求聚合 + 正文按需懒加载**：启动仅需 1 次 `GET /api/bootstrap` 返回轻量列表元数据，点击阅读邮件时按需拉取完整 `body_html` / `raw_headers` 并永久缓存至浏览器 IndexedDB。
- **智能省流调度**：支持自定义轮询周期（默认 180s）、并发池调节、页面切后台自动暂停轮询、多标签页主控互斥（`BroadcastChannel` + 租约锁）与 HTTP 429 自动退避。

### 3. 🧹 一键已读 / 一键删除 & 批量操作（同步远端 Outlook）
- **一键操作**：针对当前筛选视图（所选账号 / 文件夹 / 未读 / 验证码 / 搜索关键词）提供 **「✓ 一键已读」** 与 **「🗑 一键删除」**。
- **批量多选**：支持开启多选模式、三态全选、悬停直接勾选、**Shift + 点击范围连选**，批量执行「标为已读」「标为未读」「删除」。
- **远端 Outlook Graph `$batch` 同步**：按账号每 20 封打包 1 个 Graph `$batch` 请求同步远端 `PATCH ?$select=id,isRead` / `DELETE`；遇到仅含 `Mail.Read` 权限的 `403` 账号时自动优雅降级并明确提示，同时推进增量水位线确保已删邮件不会复活。
- **实时进度横幅**：批量/一键执行期间顶部展示实时加载动画、阶段说明、动态进度条、分批计数与耗时秒数。

### 4. 👥 多用户权限隔离、验证码雷达与万级账号管理
- **首任超管自动提权**：系统首次初始化时，首位注册用户自动成为**超级管理员 (`admin`)**，后续注册为普通用户 (`user`)，严格按用户 ID 物理隔离数据；内置无状态 HMAC-SHA256 矢量 SVG 图形验证码防爆破。
- **验证码雷达**：自动识别中英文与 HTML 样式中的 4~8 位数字/字母验证码，过滤年份与常见停用词，列表与正文页均支持一键复制。
- **万级账号资产管理**：支持多格式混贴导入（两段式 / 四段式 / JSONL / CSV）、标签注释、状态筛选分页、一键复制邮箱、滚动最新 Refresh Token 导出，以及失效死号一键清理（同步清理孤儿邮件）。
- **安全沙箱阅读器**：邮件 HTML 经 `DOMPurify` 消毒后在 `iframe` 沙箱中渲染，支持切换纯文本预览与 RFC822 原始报头查看。

---

## 🐳 方式一：Docker Compose 一键部署（推荐）

官方自动构建的多架构镜像已托管至 GitHub Container Registry (`ghcr.io`)，原生支持 `linux/amd64` 与 `linux/arm64`（树莓派 / ARM VPS 开箱即用）。

### 1. 准备 `docker-compose.yml`

```yaml
services:
  cf-outlook:
    image: ghcr.io/jbtt-2025/cf_outlook:latest
    container_name: cf-outlook
    restart: always
    ports:
      - "8080:8080"
    volumes:
      - ./data:/data
    environment:
      - PORT=8080
      - GIN_MODE=release
      - DB_DRIVER=sqlite
      - DB_DSN=/data/outlook.db
      # 请务必替换为随机长字符串，用于签发登录 JWT
      - JWT_SECRET=请替换为你自己的高强度随机密钥
```

*(仓库根目录已内置包含 SQLite / MySQL 5.7 / MySQL 8 / PostgreSQL 注释模板的完整 [`docker-compose.yml`](docker-compose.yml))*

### 2. 启动服务

```bash
docker compose up -d
```

### 3. 访问并初始化管理员
打开浏览器访问 `http://<你的服务器IP>:8080`，按向导注册**首位用户即自动成为系统超级管理员**。

### 更新到最新版本

```bash
docker compose pull && docker compose up -d
```

---

## 🐋 方式二：Docker 单命令极速启动

无需配置文件，单条命令即可拉起默认 SQLite 持久化实例：

```bash
docker run -d \
  --name cf-outlook \
  --restart always \
  -p 8080:8080 \
  -v $(pwd)/data:/data \
  -e JWT_SECRET="请替换为随机长字符串" \
  ghcr.io/jbtt-2025/cf_outlook:latest
```

---

## 📦 方式三：预编译单文件二进制部署（免 Docker）

适合直接在 Linux / macOS / Windows 宿主机运行，零额外依赖。

### 1. 下载对应平台二进制包
前往 [GitHub Releases](https://github.com/jbtt-2025/cf_outlook/releases) 查找最新的 **`go-v*`**（Go Edition）版本：

- Linux x86_64：`cf_outlook_<ver>_linux_amd64.tar.gz`
- Linux ARM64：`cf_outlook_<ver>_linux_arm64.tar.gz`
- Windows x86_64：`cf_outlook_<ver>_windows_amd64.zip`
- macOS Apple Silicon / Intel：`cf_outlook_<ver>_darwin_arm64.tar.gz` / `darwin_amd64.tar.gz`

### 2. 解压并运行（Linux 示例）

```bash
tar -xzf cf_outlook_*_linux_amd64.tar.gz
chmod +x cf_outlook

# 方式 A：直接命令行传环境变量运行（默认在当前目录生成 outlook.db）
PORT=8080 JWT_SECRET="your_random_secret_key" ./cf_outlook

# 方式 B：同目录放置 .env 文件后直接启动（程序会自动加载 .env）
./cf_outlook
```

### 3. 配置 systemd 后台常驻服务（可选）

```ini
# /etc/systemd/system/cf-outlook.service
[Unit]
Description=CF Outlook Batch Manager (Go Edition)
After=network.target

[Service]
Type=simple
WorkingDirectory=/opt/cf-outlook
ExecStart=/opt/cf-outlook/cf_outlook
Environment=PORT=8080
Environment=GIN_MODE=release
Environment=DB_DRIVER=sqlite
Environment=DB_DSN=/opt/cf-outlook/data/outlook.db
Environment=JWT_SECRET=请替换为高强度随机密钥
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

```bash
mkdir -p /opt/cf-outlook/data
systemctl daemon-reload
systemctl enable --now cf-outlook
systemctl status cf-outlook
```

---

## ⚙️ 环境变量与多数据库配置指南

程序启动时会自动读取运行目录下的 `.env` 文件及系统环境变量（参考 [`common/config.go`](common/config.go)）：

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | HTTP 服务监听端口 |
| `GIN_MODE` | `release` | Gin 运行模式（`release` 或 `debug`，`debug` 会打印详细 SQL 与请求日志） |
| `JWT_SECRET` | 内置默认值 | **生产环境强烈建议自定义**；JWT 签名密钥（亦兼容 `SESSION_SECRET` 别名） |
| `CAPTCHA_SECRET` | 内置默认值 | 图形验证码 HMAC 签名密钥（可选自定义） |
| `SQL_DSN` | *(空)* | 快捷数据库连接串（自动根据前缀推断驱动：`postgres://`、`@tcp(` / `mysql://`，其余视为 `sqlite`） |
| `DB_DRIVER` | `sqlite` | 显式指定数据库驱动：`sqlite` / `mysql` / `postgres` |
| `DB_DSN` | `outlook.db`（Docker 为 `/data/outlook.db`） | 数据库连接字符串或 SQLite 文件路径 |
| `DEFAULT_CLIENT_ID` | `9e5f94bc-e8a4-4e73-b8be-63364c29d753` | 导入账号未指定时的默认微软 OAuth Client ID |

### 数据库连接示例

#### 1. SQLite（默认，推荐个人及中小规模使用）
```env
DB_DRIVER=sqlite
DB_DSN=/data/outlook.db
```
*(自动开启 `WAL` 日志模式与 `busy_timeout=5000`，兼顾读写并发与零维护)*

#### 2. MySQL 5.7 / 8.0（适合高并发与海量账号）
```env
DB_DRIVER=mysql
DB_DSN=root:yourpassword@tcp(127.0.0.1:3306)/outlook?charset=utf8mb4&parseTime=True&loc=Local
```
*(也可直接设置 `SQL_DSN=...`，无需再填 `DB_DRIVER`；需提前创建空库 `CREATE DATABASE outlook CHARACTER SET utf8mb4;`)*

#### 3. PostgreSQL
```env
SQL_DSN=postgres://postgres:yourpassword@127.0.0.1:5432/outlook?sslmode=disable
```
*(或使用 GORM 格式：`DB_DRIVER=postgres` + `DB_DSN=host=127.0.0.1 user=postgres password=yourpassword dbname=outlook port=5432 sslmode=disable`)*

> 💡 **反代提示（Nginx / Caddy）**：若通过反向代理接入域名，请为 `/api/accounts/sync-stream` 关闭代理缓冲以保证 SSE 流式同步实时输出：
> ```nginx
> location /api/accounts/sync-stream {
>     proxy_pass http://127.0.0.1:8080;
>     proxy_http_version 1.1;
>     proxy_set_header Connection "";
>     proxy_buffering off;
>     proxy_cache off;
>     chunked_transfer_encoding on;
> }
> ```

---

## 🛠️ 本地开发与源码编译

### 环境要求
- **Node.js** `>= 22`（用于构建前端静态资源）
- **Go** `>= 1.27.5`（`Dockerfile` 使用 `1.27`）

### 1. 从源码编译一体化单文件二进制

```bash
# 1. 安装前端依赖并编译 dist/（main.go 通过 //go:embed dist/* 内嵌）
npm install
npm run build

# 2. 编译纯静态 Go 二进制（零 CGO）
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o cf_outlook .

# 3. 启动服务
./cf_outlook
```

### 2. 前后端联调开发模式

```bash
# 终端 1：启动 Go 后端（监听 :8080）
GIN_MODE=debug go run .

# 终端 2：启动 Vite 前端热更新（监听 :5173）
npm run dev
```

### 3. 运行全套自动化测试

```bash
# Go 后端单元测试与路由集成测试
go test -v -count=1 ./...

# 前端 TypeScript 类型检查
npm run typecheck

# 前端与共享模块单元测试
npm test
```

---

## 🔌 核心 API 接口一览

所有受保护接口均采用 `Authorization: Bearer <JWT>` 鉴权，并按当前用户 ID 强制隔离：

| 模块 | 方法与路径 | 说明 |
| --- | --- | --- |
| **初始化** | `GET /api/bootstrap` | 首屏聚合接口，单次返回用户信息、账号列表与轻量邮件元数据 |
| **认证** | `GET /api/auth/status`、`GET /api/auth/captcha` | 查询是否已初始化管理员、签发无状态 SVG 图形验证码 |
| **认证** | `POST /api/auth/register`、`POST /api/auth/login` | 注册（首位自动为超管）、登录签发 7 天 JWT |
| **认证** | `GET /api/auth/me`、`POST /api/auth/change-password` | 获取当前用户信息、修改密码 |
| **管理员** | `GET /api/admin/users`、`PUT/DELETE /api/admin/users/:id` | 用户列表、切换角色/启停状态、删除用户及其资产 |
| **管理员** | `POST /api/admin/users/:id/reset-password` | 重置指定用户密码 |
| **账号** | `GET /api/accounts`、`POST /api/accounts/import` | 分页查询账号、批量 UPSERT 导入凭证 |
| **账号** | `POST /api/accounts/sync-stream` | **SSE 流式批量同步**（Graph `$batch` 双箱增量拉取 + 滚动 RT 写回） |
| **账号** | `POST /api/accounts/:id/sync`、`PUT /api/accounts/:id/tags` | 单账号即时同步、修改标签注释 |
| **账号** | `DELETE /api/accounts/:id`、`POST /api/accounts/purge-dead` | 删除单账号、一键清理死号及关联邮件 |
| **邮件** | `GET /api/emails`、`GET /api/emails/:id` | 轻量邮件列表查询、单封邮件正文与原始报头按需懒加载 |
| **邮件** | `POST /api/emails/batch-read`、`POST /api/emails/batch-delete` | **一键/批量已读与删除**（支持 `ids` 与筛选条件 `filter`，联动远端 Graph `$batch`） |
| **邮件** | `POST /api/emails/:id/read`、`DELETE /api/emails/:id` | 单封邮件已读切换与删除（同步远端） |

---

## 📁 代码库目录结构

```text
cf_outlook/
├── main.go                        # 程序入口：配置加载、AutoMigrate、内嵌 dist/* 与优雅关机
├── Dockerfile                     # 多阶段构建（Node 22 + Go 交叉编译 + Alpine 20MB 极简运行镜像）
├── docker-compose.yml             # Docker Compose 部署编排（含 SQLite / MySQL / PostgreSQL 示例）
├── common/
│   ├── config.go                  # 环境变量加载、SQL_DSN 驱动自动识别与微软 OAuth 端点配置
│   └── database.go                # GORM 多数据库连接池与 SQLite WAL 优化
├── model/
│   ├── init.go                    # GORM AutoMigrate 入口
│   ├── user.go                    # 用户表与管理员统计查询
│   ├── account.go                 # 账号凭据、增量水位线与批量导入
│   └── email.go                   # 邮件元数据分离查询、INSERT IGNORE 与批量已读/删除事务
├── service/
│   ├── auth.go                    # PBKDF2-SHA256 密码散列与 HMAC-SHA256 JWT
│   ├── captcha.go                 # 无状态 SVG 动态图形验证码
│   ├── code_parser.go             # 验证码智能提取引擎
│   └── graph.go                   # 微软 OAuth 轮换、AT 缓存与 Graph $batch 增量/批处理客户端
├── controller/                    # HTTP / SSE 路由控制器 (auth / admin / account / email / proxy)
├── middleware/                    # JWT 鉴权、管理员守卫、CORS 与内嵌 SPA 静态托管中间件
├── router/                        # Gin 路由注册与全链路集成测试
├── src/                           # Vue 3 + TypeScript + Tailwind + Dexie 前端三栏工作台
├── functions/                     # 同步保留的 Cloudflare Pages Functions 边缘网关源码
└── .github/workflows/
    └── go-release.yml             # 推送 go_version / go-v* 自动编译多平台二进制与推送 ghcr.io 镜像
```

---

## 🔒 隐私与安全性说明

1. **100% 私有自托管**：所有邮箱账号、密码、Refresh Token 与邮件缓存均保存在你自己的 SQLite / MySQL / PostgreSQL 数据库中，绝不上传至任何第三方服务器。
2. **严格多用户隔离**：业务层与 SQL 查询均以 `user_id` 强隔离，普通用户无法越权访问他人数据。
3. **密码与防爆破保护**：密码经 `PBKDF2-SHA256`（100,000 次迭代 + 随机盐）加密存储；登录与注册受无状态 HMAC 动态图形验证码保护；**线上部署请务必通过 `JWT_SECRET` 设置独立的强随机密钥**。
4. **HTML 沙箱隔离**：邮件正文严格经 `DOMPurify` 消毒并在受限 `iframe` 沙箱中渲染，防止 XSS 与恶意脚本执行。

---

## 📄 开源协议

本项目基于 **[GNU General Public License v3.0 (GPL-3.0)](LICENSE)** 协议开源。
