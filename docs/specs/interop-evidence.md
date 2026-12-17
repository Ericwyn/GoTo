# B08 基础互操作与便携包工程证据文档（候选草案）

> **状态声明**：本文档记录任务 `B08`（基础互操作：cURL / Postman / 原生便携包导入导出）的候选工程契约、版本兼容矩阵、降级/损失报告分类与压缩包安全边界。文中涉及的便携包清单结构与兼容矩阵属于 **待架构/集成评审确认的候选方案（Candidate Specification）**，不单方面声称公开格式已最终冻结。

---

## 1. 范围与边界（Scope & Non-Goals）

### 1.1 B08 负责范围
1. **cURL 纯 Go 参数解析导入与可选脱敏导出**：
   - 纯 Go 状态机词法/参数解析器，**绝不调用系统 Shell（`sh`/`bash`/`zsh`/`cmd`/`powershell`）或外部进程**。
   - 桌面端将单条 `curl` 命令打开为未保存的请求，显式保存才写入 `.goto/collections/`。可预览、复制或保存当前请求的命令，分享前请勾选脱敏。
2. **Postman Collection / Environment 明确版本矩阵导入与导出**：
   - 识别并转换 Postman Collection `v2.1.0` 与 `v2.0.0`，以及 Postman Environment（`values` 变量集）。
   - 对旧版 Postman Collection `v1.0` 或未知 JSON 结构给出明确版本/格式不支持诊断。
   - **绝不执行** `event`（`prerequest` / `test`）脚本，将其纳入损失报告（`LossReport`）。
3. **原生请求 / 文件夹 / 完整项目便携包（Portable Bundle）导出与导入**：
   - 支持按 **单请求（Request）**、**文件夹子树（Folder）**、**完整项目（Project）** 三个粒度导出与导入 `.goto-bundle.zip`。
   - 携带关联公开依赖（引用的 `auth/*.auth.yaml`、`docs/*.md`、`assets/*` 及项目内相对路径请求体附件）。
   - 严格排除真实 Secret 值、Cookie、本地执行历史、设备配置（`config.json`、`local-files.json`）、测试/性能报告及宿主机绝对路径。
4. **预览优先与可逆事务（复用 B01 `ChangeSet` + B05 `Redactor`）**：
   - 导入分两阶段：**阶段一（Stage & Preview）** 只在内存中计算目标路径、ID 映射、引用重写、变量/Secret 来源、损失报告与冲突列表；**阶段二（Confirm & Apply）** 经用户确认后通过 `ChangeSet.Apply()` 原子落盘，中途失败自动回滚，成功应用后支持 `Receipt.Rollback()` 一键撤销。

### 1.2 明确分流与非本卡范围
- **OpenAPI 3.0/3.1/3.2 与 Swagger 2.0**：规范契约导入/导出与双向同步归属任务 **A03**。B08 检测器识别到 `openapi` 或 `swagger` 顶层字段时，返回明确的 `openapi-routed-to-a03` 分流诊断（`CanApply = false`），**绝不声称已实现 OpenAPI 转换**。
- **同实例打开项目间普通拖拽/移动**：归属任务 **B02**，B08 聚焦外部格式与便携归档包的输入输出。

---

## 2. cURL 解析与导出矩阵

### 2.1 词法与安全边界
- 识别 `curl`、`curl.exe` 及带路径的可执行文件名。可带 UTF-8 BOM、开头的 `#` 注释、`$ ` 提示符或 PowerShell 的 `& ` 调用符。按命令中的引号、转义和续行特征判断格式，不依赖粘贴时的操作系统。支持 LF 和 CRLF。
  - **Bash / zsh**：单引号、双引号、反斜杠续行、常用 ANSI-C `$'...'` 转义（八进制、十六进制、Unicode 和成对的 UTF-16 代理项）。
  - **CMD**：`^` 续行、双引号内的反斜杠及成对双引号、浏览器 `^"…^"` 包裹的参数、`^"^"` 与 `^\^"` 两种内部引号、转义的百分号与 `&`。
  - **PowerShell**：反引号续行和双引号内的常见转义、单引号重复、单引号和双引号 here-string。只导入 cURL 命令，不把 `Invoke-WebRequest` 或脚本当成 cURL。
- 已在引号内转义的 URL 方括号、花括号按 curl 通配语法还原，显式指定 `-g` / `--globoff` 时保留反斜杠。不会展开 URL 通配符产生多个请求。
- 支持短选项组合及紧贴取值（如 `-fsSLXPOST`、`-m2.5`）、`--选项=值` 和 `--`。先按选项语法取值，再决定能否映射到请求；即使不导入代理选项，`--noproxy '*'` 和 `--proxy https://proxy.example` 也不会占用目标地址。
- 每次导入一条请求。多个 URL 取首个并提示；遇到 `--next`、缺失必需参数或无法表示的文件与内联数据混合时要求拆分或更正，不把不同请求的凭据和正文合并。
- **Shell 构造拦截与告警**：
  - 只读字面参数，**不调用 Shell，不求值环境变量或执行子命令**。按相应终端的引号规则区分数据和指令；遇到命令替换、管道、多命令串联或重定向等结构时阻止导入，返回 `curl-shell-construct-blocked` 诊断或解析错误。无法从没有终端特征的单行命令推断所有引号语义，导入后需核对请求。

### 2.2 参数映射表

| cURL 参数 | GoTo 映射行为 | 损失/脱敏规则 |
|---|---|---|
| `<URL>` / `--url <URL>` | 解析为基础 URL 与 `Query` 切片（保留重复键顺序） | 缺失 scheme 时默认补齐 `http://` 并记录提示；URL 密码、按名称识别的敏感查询值转为 Secret 引用 |
| `-m` / `--max-time` | 正数秒（支持小数）映射为请求超时 | `0` 不能关闭 GoTo 默认超时，显示提示；设备总超时仍有优先级 |
| `--url-query` | 追加查询参数；`+` 前缀按已编码查询串处理 | `-G` 同时提供数据时使用 `-G` 数据 |
| `-X` / `--request <METHOD>` | 映射为大写 HTTP Method | 若未显式指定且存在 `-d`/`-F`/`--json` 则推导为 `POST`；`-I`/`--head` 推导为 `HEAD`；`-G`/`--get` 强制 `GET` 并将 `-d` 转为 Query |
| `-H` / `--header <K: V>` | 保留重复请求头；`K;` 发送空值，`K:` 禁用对应的可关闭自动头 | `-H @filename` 不读取本地文件；敏感凭据默认转为 Secret 引用 |
| `-u` / `--user <user:pass>` | 映射为 `AuthConfig{Type: "basic", Username: user, Password: "{{secret.<slot>}}"}` | 原始密码注册至 `Redactor`，绝不明文落盘，记入 `SecretBindings` |
| `-b` / `--cookie <data>` | 转为脱敏占位符或安全提示，不将真实会话 Cookie 明文固化入共享库 | 记录 `curl-cookie-scrubbed`（真实 Cookie 属于本地私有态） |
| `-A` / `--user-agent <ua>` | 映射为 `User-Agent` 请求头 | 原样保留 |
| `-e` / `--referer <url>` | 映射为 `Referer` 请求头 | 原样保留 |
| `-d` / `--data` / `--data-raw` / `--data-ascii` / `--data-binary` | 根据 `Content-Type` 或结构映射为 `json`、`form-urlencoded` 或 `raw` Body | `-d @filepath` 不直接内联宿主机私密文件内容，转为 `local:<slot>` 逻辑槽位并记录绑定提醒 |
| `--data-urlencode <expr>` | 与 `-d` 按命令顺序组合，保留重复字段；不能无损映射为表单行时保留原始正文 | `name@file` 等需要读取并编码文件的形式请改为内联值 |
| `--json <payload>` | 连续片段拼接，补齐未显式覆盖的 `Content-Type` 和 `Accept` | 合法 JSON 经过结构化编码，空白与键顺序可能变化；非法 JSON 保留为文本，`@file` 转为本地槽位 |
| `-T` / `--upload-file` | 导入为文件请求体，默认 `PUT` | 需绑定本地文件并确认完整目标路径 |
| `-F` / `--form` / `--form-string` | `-F` 的 `@file` / `<file` 转为本地文件槽位，识别 `;type=`、`;filename=` 和带引号的分号 | `--form-string` 保留字面量，不把 `@`、`<` 当文件指令 |
| `--compressed` | 记录兼容说明（GoTo HTTP 传输层默认支持压缩协商） | 无损 |
| `-k`/`--insecure`、`--noproxy`、`--proxy`、`--cert`、`--key`、`-L`/`--location`、`-o`/`--output` 等 | 不写入共享 Request 模型；发送时仍使用 GoTo 的网络设置 | 逐项记录 `curl-flag-unsupported` 损失条目 |

### 2.3 桌面端导出与往返

- 导入只打开未保存的调试标签；未指定鉴权时不继承当前项目的默认凭据。导出使用编辑器快照，与发送共享变量解析、API Key 位置、JSON 转义、表单编码和自动媒体类型。不会为预览刷新 OAuth 令牌或读取附件。
- “生成代码”默认选择 **Bash / zsh**，也可选 **CMD** 或 **PowerShell 7.3+**。三种格式共用请求参数，最后按终端分别转义。选择在当前窗口中保留，切换终端不重置脱敏开关。默认导出可能包含真实凭据。分享前勾选脱敏并检查网址、请求头和正文；任意自由文本中的敏感内容无法全部自动识别。保存到文件时使用系统保存对话框和私有原子写入。
- Windows 格式显式调用 `curl.exe`。CMD 仅针对关闭延迟扩展的交互式命令提示符，不适用于 `.bat`；对多行参数、可能发生变量展开的内容或超过 8191 个 UTF-16 码元的命令，清空预览并提示改用其他终端。PowerShell 输出面向 Windows 上 7.3+ 的默认原生参数传递模式，不面向 Windows PowerShell 5.1。所有格式都拒绝 NUL 字节。
- 导出保留显式超时，空正文与无正文分开处理；普通 multipart 文本使用 `--form-string`，边界由 curl 生成。请将 `<local:槽位>` 替换为本机路径；项目相对路径以 `.goto/` 为基准。

### 2.4 持续回归

- `internal/core/testdata/curl/` 使用合成的 Chrome、Firefox、Postman、Apifox 和 PowerShell 风格样例，不含真实请求或凭据。`TestCURLClipboardMatrix` 先对照独立预期检查方法、URL、重复查询、请求头和正文，再检查各终端导出、脱敏与重导入。`TestCURLPostmanFiles` 单独验证多个文件槽位及文本字段。
- `TestCURLDraftNoProxyExportReimportAndSend` 用本地回环服务检查原始草稿和三种格式的重导入请求。`TestCURLShellSelector…` 检查实际控件切换、脱敏、预览与文件的一致性、错误后恢复。它们不执行复制的命令，不能替代真实终端验证。

```sh
go test -count=1 ./internal/core ./internal/desktop -run 'CURL|TestHeaderExport'
go test ./internal/core -run '^$' -fuzz '^FuzzCURLShellRoundTrip$' -fuzztime=20s
```

---

## 3. Postman 版本兼容与降级矩阵

### 3.1 版本识别矩阵

| 格式类型 | 识别特征 | 支持状态 |
|---|---|---|
| **Postman Collection v2.1.0** | `info.schema` 含 `/collection/v2.1.0/` | **支持（导入 + 导出）** |
| **Postman Collection v2.0.0** | `info.schema` 含 `/collection/v2.0.0/` | **支持（导入，导出统一为 v2.1.0）** |
| **Postman Collection v1.0** | 顶层含 `requests` 数组 + `order` 数组且无 `info.schema` | **明确拒绝**（返回 `postman-v1-unsupported` 诊断，提示先在 Postman 升级至 v2.1） |
| **Postman Environment** | `_postman_variable_scope == "environment"` 或含 `name` + `values[]` | **支持（导入 + 导出）** |
| **OpenAPI 3.x / Swagger 2.0** | 顶层含 `openapi: "3..."` 或 `swagger: "2.0"` | **明确分流至 A03**（返回 `openapi-routed-to-a03` 诊断） |

### 3.2 字段转换与损失规则
- **目录与请求树**：递归转换 `item[]`；含子 `item` 的节点转为 `.goto/collections/<path>/folder.yaml` + 可选说明文档；含 `request` 的节点转为 `req-<slug>.request.yaml`。
- **认证（Auth）**：
  - `noauth` -> `type: none`
  - 未设置（继承父级） -> 省略 `auth`（继承父目录或集合默认身份）
  - `bearer` -> `type: bearer`（若 token 为字面量机密，转为 `{{secret.<slot>}}` 并在 `SecretBindings` 登记；若已为 `{{var}}` 模板则保留）
  - `basic` -> `type: basic`（密码转为 `{{secret.<slot>}}` 或保留 `{{var}}`）
  - `apikey` -> `type: api-key`（映射 `key`、`value`、`in: header|query`）
  - `oauth2` / `awsv4` / `digest` / `hawk` / `ntlm` -> 降级为 `none` 并在 `Losses` 中报告 `postman-auth-unsupported`。
- **请求体（Body）**：
  - `raw`：按 `options.raw.language` 或内容特征映射为 `json`、`xml` 或 `raw`。
  - `urlencoded`：映射为 `form-urlencoded`（保留 `disabled -> enabled: false`）。
  - `formdata`：`type: "text"` 映射为文本字段；`type: "file"` 若 `src` 为宿主机绝对路径或外置文件名，映射为 `local:<slot>` 并在 `LocalFileSlots` 与 `Losses` 中提示本地绑定。
  - `file`：映射为 `mode: binary` + `local:<slot>`。
  - `graphql`：将 `query` 与 `variables` 组装为标准 JSON Body（`{"query": ..., "variables": ...}`），并记录 `postman-graphql-converted-to-json` 提示。
- **变量与 Secret**：
  - Collection `variable[]` 与 Environment `values[]`：
    - `type == "secret"` 或键名匹配敏感词（`secret`/`token`/`password`/`api_key`/`private_key` 且含非空字面值）：**绝不将明文写入 `variables`**，记入 `Environment.Secrets` 列表，引用点使用 `{{secret.<name>}}`，原始值注册进 `Redactor`。
    - 普通变量写入 `Environment.Variables`。
- **脚本与扩展（绝不执行）**：
  - `event`（`listen: "prerequest"` / `"test"`）：**严禁执行任何 JavaScript**，每个非空脚本块生成一条 `postman-script-ignored` 损失记录（标明来源路径与行数）。
  - `response`（保存的响应示例）与 `protocolProfileBehavior`：记录 `postman-saved-response-ignored` / `postman-protocol-profile-ignored`。

---

## 4. 原生便携包（`.goto-bundle.zip`）候选结构与安全边界

### 4.1 候选清单结构（`bundle-manifest.yaml`）
便携包为标准 ZIP 归档，根目录包含 `bundle-manifest.yaml` 以及相对 `.goto/` 的安全子集文件：

```yaml
schemaVersion: 1
bundleKind: request # request | folder | project
sourceProjectName: Demo API
rootTargetRel: collections/orders/req-create-order.request.yaml
entities:
  - kind: request
    id: req-create-order
    relPath: collections/orders/req-create-order.request.yaml
  - kind: auth
    id: auth-orders-bearer
    relPath: auth/auth-orders-bearer.auth.yaml
  - kind: doc
    id: docs/orders.md
    relPath: docs/orders.md
publicAttachments:
  - assets/diagram.png
  - testdata/sample.json
requiredSecrets:
  - orders_api_token
requiredLocalSlots:
  - invoice_pdf
excludedCategories:
  - secrets
  - cookies
  - history
  - device-config
  - reports
  - host-paths
```

### 4.2 导出净化规则（Redaction & Exclusion）
1. **排除项**：绝不打包 `local-files.json`、`config.json`、会话 Cookie、执行历史、测试/性能报告或任何 `.tmp-*` / `.DS_Store` 文件。
2. **宿主路径剥离**：若 Request Body 或 Multipart 字段引用了 `local:<slot>`，便携包仅保留 `local:<slot>` 逻辑槽位并在 `requiredLocalSlots` 中声明，绝不导出 `local-files.json` 中的宿主机真实路径。
3. **机密隔离**：若 Environment 或 Auth 包含字面量机密，导出前通过 `Redactor` 与敏感键检测剥离字面值，仅在 `requiredSecrets` 与 `secrets` 列表中保留名称。
4. **公开依赖随包携带**：导出单请求或文件夹时，自动分析并打包其引用的：
   - `auth.ref` 指向的 `auth/<id>.auth.yaml`（含父级 `folder.yaml` 链上引用的共享身份）；
   - `documentation` 指向的 `docs/*.md` 及文档内引用的 `assets/*` 相对路径资源；
   - `body.file` 或 `multipart` 中位于项目根目录内的相对路径公开附件（受大小上限约束）。

### 4.3 冲突策略与复制 ID 映射（Conflict Policy）
导入至现有项目时提供四种显式冲突策略：
- `fail`（默认安全策略）：当目标路径或实体 ID 已存在时，在 Preview 阶段标记冲突并将 `CanApply` 设为 `false`，阻止静默覆盖。
- `rename`（复制新 ID 并重写引用）：为冲突的 Request / Folder / Auth 分配全新稳定 ID 与文件名（例如 `req-create-order-copy-2`），并**自动重写同一导入批次内部的 `auth.ref` 与 `documentation` 引用**，确保副本自洽。
- `overwrite`（基线校验覆盖）：对已存在文件生成 `ChangeUpdate` 操作并绑定当前磁盘文件 `ExpectedBaseline` SHA-256 摘要；若确认应用前外部发生并发修改，`ChangeSet.Apply()` 拒绝落盘并回滚。
- `skip`（跳过已存在项）：仅导入不存在的新增实体与依赖。

### 4.4 压缩包防攻击边界（Archive Hardening）
在 `StagePortableBundleImport` 解析阶段即强制执行以下限制（默认值可通过 `ArchiveLimits` 收紧）：
- `MaxArchiveBytes`: `64 MiB`（归档总字节上限）
- `MaxEntryCount`: `2,000`（归档内条目总数上限）
- `MaxEntryBytes`: `16 MiB`（单文件解压后真实读取字节上限，使用 `io.LimitReader` 实测字节流，不盲信 ZIP Header 的 `UncompressedSize64`）
- `MaxTotalUncompressedBytes`: `128 MiB`（全包累计解压真实字节上限）
- `MaxCompressionRatio`: `100:1`（对非微小文件检测高压缩比解压炸弹）
- **路径与类型硬化**：
  - 拒绝任何含 `..`、前导 `/`、反斜杠 `\`、Windows 盘符（`C:`）、控制字符或空白尾缀的条目名；
  - 拒绝任何符号链接条目（`hdr.Mode() & os.ModeSymlink != 0`）或非常规文件（FIFO/Device/Socket）；
  - 落盘阶段复用 B01 `Store` / `ChangeSet` 的逐级 `os.Lstat` 符号链接校验，防止通过项目内预置软链逃逸出项目根目录。
