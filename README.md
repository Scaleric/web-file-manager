# Web 文件管理系统（web-file-manager）

把服务器上的一个目录设为根目录，通过浏览器管理其中文件。单二进制部署：
后端 Go + [Chi](https://github.com/go-chi/chi) 路由框架，前端是内嵌进二进制的
现代化单页应用（无 CDN、无外部请求、无需构建前端）。只有一个管理员账号，
没有注册功能；未认证访问返回登录页。

## 功能

- **浏览与排序**：列表/网格视图、面包屑、按名称（自然序，file2 < file10）、
  修改时间、大小、类型排序（点表头或下拉框），目录优先；深色/浅色主题。
- **创建/上传**：新建文件/文件夹；按钮上传文件或整个文件夹；拖拽文件或
  文件夹到页面上传，保留目录结构（含空文件夹），带进度条、可取消；
  同名文件默认不覆盖，上传后可选择覆盖重传。
- **在线编辑**：UTF-8 文本文件直接在网页编辑保存（行号、Tab、Ctrl+S、
  自动换行开关）；保存是原子写，并检测文件在打开后被改动（冲突时拒绝覆盖）。
- **下载**：单文件下载支持断点续传（Range）；多选文件、或选择目录时，
  服务端流式打包为 zip 下载（不落临时文件，大文件不占内存）。
- **删除**：多选删除，删除前弹窗二次确认列出全部项目；服务端也拒绝
  未确认的删除请求。
- **重命名、剪切/复制/粘贴、创建副本、压缩为 zip（存到服务器）、
  递归搜索文件名、查看属性**（含目录递归大小与文件数）。
- **在线预览**：图片、PDF、视频、音频在线播放/查看，均支持 Range，
  视频可拖动进度；文本预览与编辑；不支持的类型给出下载入口。
- **在线解压**：zip、tar、tar.gz、tar.bz2、单文件 .gz；解压前可预览
  条目列表，可选解压到同名子文件夹、同名文件跳过/覆盖/报错。
  7z、rar 需要第三方编解码库，不支持在线解压（请下载后解压）。
- **统一 URL 前缀**：`base_path` 配置（如 `/custom_path`），页面、API、
  静态资源、Cookie 全部在该前缀下；前缀外路径返回 404。
- **管理员认证**：本地 JSON 配置单个管理员的用户名/密码（支持明文或
  PBKDF2 哈希）；会话 Cookie（HttpOnly、SameSite）、CSRF 校验、
  登录失败限速。

快捷键：`Ctrl+K` 搜索、`F2` 重命名、`Ctrl+X/C/V` 剪切/复制/粘贴、
`Ctrl+A` 全选、`Delete` 删除、`Enter` 打开、`Esc` 关闭弹窗/取消选择。
搜索框输入即筛选当前目录，按回车从当前目录向下递归搜索。

<p align="center">
  <img src="./assets/p1.png" alt="Login Page" width="900" />
</p>

<p align="center">
  <img src="./assets/p2.png" alt="File Manager Page" width="900" />
</p>

## 快速开始

```bash
# 1. 生成配置（随机管理员密码只打印一次，配置文件权限 0600）
./web-file-manager init -root /srv/files -base-path /custom_path -listen 127.0.0.1:8080

# 2. 启动
./web-file-manager -config config.json
# 浏览器打开 http://127.0.0.1:8080/custom_path/ ，用打印的账号密码登录
```

也可以手工写配置，参考 `config.example.json`：

```json
{
  "listen": "127.0.0.1:8080",
  "root_dir": "/srv/files",
  "base_path": "/custom_path",
  "admin": { "username": "admin", "password": "改成你的密码" }
}
```

### 配置项

| 字段 | 默认 | 说明 |
|---|---|---|
| `listen` | `127.0.0.1:8080` | 监听地址。放 Nginx 后面时保持回环；直连公网请配合 TLS 并改 `0.0.0.0:8080` |
| `root_dir` | `./files` | 文件根目录，不存在会自动创建。所有操作被限制在此目录内 |
| `base_path` | `/custom_path` | 统一 URL 前缀；`/` 表示无前缀 |
| `admin.username` | — | 管理员用户名（必填） |
| `admin.password` | — | 管理员密码明文（与 `password_hash` 二选一） |
| `admin.password_hash` | — | PBKDF2 哈希，见下。配置了它就忽略明文字段 |
| `trust_proxy` | `false` | 在 Nginx 等反向代理后面设为 `true`，才信任代理写入的 `X-Real-IP` / `X-Forwarded-Proto`（客户端 IP 取 `X-Real-IP`，没有时取 `X-Forwarded-For` 的最后一项，即代理追加的那项；客户端自带的前面几项可伪造，不予采信）。**设为 `true` 时 `listen` 必须保持回环**，否则任何人都能直连后端伪造这些头绕过登录限速 |
| `cookie_secure` | `auto` | `auto`（HTTPS 时加 Secure）/ `always` / `never` |
| `session_ttl_hours` | `12` | 登录会话有效期（小时） |
| `max_upload_bytes` | `0`（不限） | 单次上传请求总大小上限 |
| `max_edit_bytes` | `5242880`（5 MiB） | 在线编辑文件大小上限 |
| `max_extract_bytes` | `21474836480`（20 GiB） | 单次解压总大小上限（防 zip 炸弹） |
| `max_extract_files` | `20000` | 单次解压条目数上限 |
| `tls_cert` / `tls_key` | — | 同时配置则程序直接提供 HTTPS |

密码哈希（避免明文落盘；密码从 stdin 读，不进 shell 历史）：

```bash
read -rsp '密码: ' PW; printf '%s' "$PW" | ./web-file-manager hash-password; unset PW
# 把输出填到 config.json 的 admin.password_hash，并删掉 admin.password
```

无论哪种方式，`config.json` 都应 `chmod 600`，且不要放进 `root_dir`。

## 部署到 Nginx 后面（推荐）

程序监听回环，Nginx 终结 TLS 并按前缀转发。把 `deploy/nginx.conf.example`
里的 location 段放进现有域名的 `server {}`，同时 config.json 里设
`"trust_proxy": true`。要点：`proxy_pass http://127.0.0.1:8080;` 后面
**不要加 URI**，让 `/custom_path` 前缀原样到达程序。

换前缀时两处一起改：Nginx 的 `location` 和 config.json 的 `base_path`。

注意示例里的 `absolute_redirect off;` 不要删：程序本身只返回相对跳转
（`Location: /custom_path/`），但 Nginx 默认会把相对重定向补全成绝对地址，
从而带上监听端口（变成 `https://域名:443/custom_path/` 之类）。关掉后
浏览器按当前域名和端口解析相对路径，地址栏里就不会出现端口。

## systemd

`deploy/web-file-manager.service` 是加固过的 unit 示例（专用低权限用户、
`ProtectSystem=strict`、只可写 `root_dir`）。按注释创建用户、改路径后：

```bash
# 从 Release 下载时先校验完整性（SHA256SUMS 与二进制同目录）
sha256sum -c SHA256SUMS --ignore-missing
sudo useradd --system --home /srv/files --shell /usr/sbin/nologin filemanager
sudo install -d -o filemanager -g filemanager /srv/files   # root_dir 需预先存在；不要放在 /home 下（ProtectHome）
sudo install -m 0755 web-file-manager-linux-amd64 /usr/local/bin/web-file-manager
sudo install -d -m 0755 /etc/web-file-manager
sudo install -m 0600 -o filemanager -g filemanager config.json /etc/web-file-manager/config.json
sudo install -m 0644 deploy/web-file-manager.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now web-file-manager
journalctl -u web-file-manager -f
```

## 安全模型

- 所有路径都做根目录包含校验：`..`、绝对路径、指向根目录外的符号链接
  一律拒绝（符号链接本身可以删除/重命名，但不能穿过它读写）。
- 解压做 zip-slip 防护，跳过链接/设备等特殊条目，并有总大小与条目数上限。
- 上传/编辑/解压/打包都先写同目录临时文件再原子改名，断线不留残缺文件。
- 未认证：页面与 API 均返回 403；前缀外返回 404；登录限速
  （同一 IP 5 分钟内失败 10 次锁定 5 分钟，并发请求在校验密码前先
  预占名额，并发爆发不能绕过；IP 取自代理覆盖写入的 `X-Real-IP`，
  伪造 `X-Forwarded-For` 不能绕过限速）。示例配置的占位密码
  `change-me-please` 会被程序拒绝启动。
- 预览响应带 `nosniff`；HTML/SVG 类文件直接打开时带 CSP sandbox，
  不能借预览在本站源下执行脚本。
- 会话只存内存，重启即失效；Cookie 限定在 `base_path` 下。
- 进程以什么用户运行，就能读写什么文件——请用低权限专用用户，
  并只把需要管理的目录设为 `root_dir`。公网暴露时务必走 HTTPS。

## 已知限制

- 在线编辑只支持 UTF-8 文本（GBK 等编码会明确报错，不会写坏文件）。
- 视频/音频能否在浏览器播放取决于编码（如 mkv、avi 多数浏览器不支持），
  界面会给出下载入口。
- 7z/rar 不支持在线解压；zip/tar 家族支持。
- 单管理员、无多用户权限、无回收站（删除即永久删除，弹窗会再次确认）。
- 目录大小在列表里显示为「—」（递归统计在「属性」里），避免大目录列表卡顿。

## 从源码构建

需要 Go 1.24+（唯一第三方依赖是 Chi 路由库）：

```bash
go test ./...     # 含认证、上传目录树、打包/解压、zip-slip、符号链接逃逸等测试
make dist         # 交叉编译 linux/amd64、linux/arm64、windows/amd64、darwin/arm64
```

## 许可证

本项目采用 [GNU General Public License v3.0](LICENSE)（GPL-3.0-only）发布。
