# 简云 (Jianyun)

极简、轻量、主动触发的个人跨设备云端传输助手（文本 / 截图 / 大文件 / 历史检索 / 实时同步）。

## 特性

- **不监听后台剪贴板**：杜绝密码与隐私泄露，完全由你主动触发。
- **Mac 原生菜单栏应用**：
  - `⌥S`（Option + S）：选中任意文字或 Finder 文件，一键静默发送到云端，**不覆盖你原本的剪贴板**。
  - `⌥Space`（Option + Space）：随时呼出/收起简云浮窗。
  - **拖拽即传**：直接把文件/截图拖到顶部菜单栏云朵图标上自动上传。
- **全平台 Web 端**：内置于 Go 服务端，支持文字输入、`⌘V` 粘贴截图、拖拽文件、关键词搜索、分类筛选、置顶收藏、SSE 实时同步（手机浏览器也可直接使用）。
- **零成本大空间云端架构**：
  - 本地零配置运行：默认 SQLite + 本地磁盘存储。
  - 云端免费部署：支持 **Cloudflare R2（10GB 免费存储 + 免流量费）** S3 预签名直传 + **Neon / Supabase PostgreSQL** 免费库。

---

## 目录结构

```text
jianyun/
├── backend/      # Go (Gin + SQLite/Postgres + Local/S3(R2) + SSE)
├── web/          # React + TypeScript + Vite + Tailwind CSS
└── desktop-mac/  # 原生 macOS Swift 菜单栏应用
```

---

## 本地快速启动

### 1. 启动后端（自带 Web 界面）

```bash
cd web && pnpm install && pnpm build
cd ../backend
go run ./cmd/server
```

启动后浏览器打开 `http://localhost:8080` 即可使用（默认开发密钥为 `jianyun-dev-token`）。

### 2. 启动 Mac 菜单栏应用

```bash
cd desktop-mac
./build-app.sh
open dist/Jianyun.app
```

> 首次使用 `⌥S` 选中即发时，macOS 会提示开启「系统设置 → 隐私与安全性 → 辅助功能」权限，勾选「简云」即可。

---

## 免费云端部署（Cloudflare R2 10GB + 免费容器 + 免费 Postgres）

1. **大文件存储（10GB 免费）**：在 Cloudflare 创建一个 R2 Bucket（例如 `jianyun`），生成 S3 API Token（Access Key / Secret Key）和 Endpoint，并在 R2 Bucket 设置中添加 CORS 允许你的域名 `PUT/GET`。
2. **数据库（免费）**：在 Neon 或 Supabase 创建一个免费 PostgreSQL 实例，复制 `DATABASE_URL`。
3. **部署 Go 服务**：将本仓库部署到支持 Dockerfile 的免费容器平台（如 Koyeb / Render / ClawCloud），配置以下环境变量：
   - `API_TOKEN=你的强随机密钥`
   - `DB_DRIVER=postgres`
   - `DB_DSN=你的_DATABASE_URL`
   - `STORAGE_DRIVER=s3`
   - `S3_ENDPOINT=https://<ACCOUNT_ID>.r2.cloudflarestorage.com`
   - `S3_REGION=auto`
   - `S3_BUCKET=jianyun`
   - `S3_ACCESS_KEY_ID=...`
   - `S3_SECRET_ACCESS_KEY=...`
4. 在 Mac 菜单栏图标右键 → **连接设置**，填入你的线上域名和 `API_TOKEN` 即可跨网实时同步。
