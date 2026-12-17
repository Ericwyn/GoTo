# 错误与教训记录

所有编码代理开工、续做和派工前必读。新建 agent 时，首条任务必须明确宣告先读并遵守本文件，并将实际犯的错误和新教训写回。并行 worktree 独立追加，集成人保留合并；同类更新已有条目，不删除历史，不记录密钥或私人数据。

每条严格采用以下格式：

```markdown
**<一句话规则>**
- <哪个 commit / issue 出的事，后果是什么>
- <修复的 commit>
- Done right: <做对的例子>
- Seen N× (YYYY-MM-DD, YYYY-MM-DD).
```

Seen 只统计有证据的独立发生事件；补文档、同一事件的重复测试或重复提醒不增加次数。日期按实际发生或明确反馈日期填写；无法确认标注待核实。引入或修复 commit 尚未定位时明确写“待定位/未修复”，后续补齐，不编造哈希，也不以文档提交冒充功能修复。每条的问题/根因、修正和预防检查放进上述对应行。

**隐藏 Markdown 标记后，还必须保持编辑态的视觉和代码操作体验。**
- `a97da79`（M01）代码块只保留围栏内容与等宽字体，仍使用通用 rich input，缺少预览容器、语言栏、高亮和代码缩进；用户反馈代码块体验没有提升。详见 `docs/task-results/M02-code-block-editing.md`。
- 修复 commit：`b3b7ea5`。
- Done right: 原生代码编辑器与闲置态共用容器、主题和 lexer；实际聚焦后验证高亮、Enter/Tab、复制、滚动、保存与撤销，不能只检查标记消失或失焦预览。
- Seen 1× (2026-11-09).

**编辑与渲染必须按同一语义处理软换行，并共用真实排版度量。**
- `a97da79`（M01）新增的 rich input 按源码逐行 Shape，普通 softbreak 变成硬换行；M03 真实入口复现 README 点击后标题下移19.5 DIP，纯文本与富文本 inset 差异也会造成位移。详见 `docs/task-results/M03-stable-document-layout.md`。
- 修复 commit：`2222d88`。
- Done right: 按 AST 区分 softbreak/hardbreak，保留 source↔visible 映射，idle/active 共用原生排版；逐帧检查行末、baseline、文字起点、后续组件Y和滚动锚点，覆盖临界宽度/CJK/CRLF/字号变化；聚焦不改源码、Dirty或Undo。
- Seen 1× (2026-11-09).

**撤销和重做必须恢复对应事务的光标与定向选区，不能重置或猜测位置。**
- `e02b918` 引入的 docBlockUndo 在恢复文本后无条件 `Select(0,0)`；M04 用户反馈段落中间删除一字后Ctrl/Cmd+Z光标跳段首，保留编辑后的cursor也不能代表删除前位置。引入行已用 git blame 核实，详见 `docs/task-results/M04-undo-caret.md`。
- 修复 commit：`4783c7f`；原生IME确认回归加强：`7a17822`。
- Done right: canonical事务前后记录定向Anchor/Head，undo/redo按目标块映射到可见位置；同时断言正文、源/UTF-16选区和逐帧caret，覆盖Delete/Backspace、反向选区、softbreak、跨块和IME。元数据有界，未知事务明确回退，不另建正文历史。
- Seen 1× (2026-11-09).

**代理必须完成自己能执行的验收，并明确区分自动化、真实窗口和实机输入法证据。**
- 用户在2026-11-10询问“验收是你去还是我去手动验证”，指出长期登记待实机验收而未继续闭环的责任问题；关联账本§47–50，未定位单一引入commit。后果是验证负担留给用户，自动化未覆盖的真实交互问题持续暴露。
- 修复 commit：责任和派工约定记录于 `08eb3d6`、`33c0338`；完整实机验收仍未完成，这些文档提交不代表验收通过。
- Done right: 主代理负责用例、可执行端到端/真实窗口、故障回归与证据；用户仅协助无法访问的平台或真实候选窗。逐项标明已实现/自动验证/实机验证/未验证，headless注入和PNG不得冒充真实IME，agent done不得替代验收。
- Seen 1× (2026-11-10).

**判断当前缺口前，必须核对主线代码和最新集成证据，不能照搬历史交付限制。**
- 正式版差距复核发现旧来源报告仍写“未接线/未执行测试”，而 `545d91f` 等后续主线集成已经完成相应入口与验证；这是新旧状态并存的文档问题，未定位单一引入commit。直接照搬会误报缺口、重复派工或恢复旧实现。
- 修复 commit：`545d91f`、`a1c06ae` 的集成状态记录提供当前证据；`33c0338` 记录复核规则。旧报告保留为历史，不代表所有状态文档已完成统一更新。
- Done right: 先查HEAD、生产入口、最新集成报告和账本，明确区分来源时状态与当前状态；合并记录保留双方证据并追加新状态，不单边取旧记录、不丢弃另一方记录。
- Seen 1× (2026-11-10).

**行/步骤并发共享的可变状态必须在锁内读写，新增的并发入口要单独跑 `-race` 验证。**
- F01 第二阶段（`e3ba1c4` 之后的未提交改动）新增 OAuth `ApplyAuth` 成功后向 `Runner.knownSecrets` 追加令牌值，同时 `buildAttemptPlan`/`dataset.go` 在其他行 goroutine 中读同一底层数组；普通 `go test` 全绿，只有 `go test -race ./internal/desktop -run TestRunnerOAuth` 报 data race。若只跑默认测试就会把真实并发缺陷当成通过交付。
- 修复 commit：`568285c`（`internal/runner/prepare.go` 增加 `secretsMu sync.Mutex` 与 `rememberSecrets`/`knownSecretSnapshot`，`runner.go`、`schema_adapter_report.go` 全部改走这两个入口）。
- Done right: 先列出哪些字段会被 row/step goroutine 并发访问，读路径返回快照副本、写路径统一走加锁方法，不在持锁期间做注册/校验等重活；新增任何并发路径后至少对该包跑一次 `-race`，而不是只跑全量默认测试。
- Seen 1× (2026-11-10).

**headless UI 断言不能依赖固定高度内层滚动区里行的几何位置。**
- F01 第二阶段 `TestRunnerResultViewRendersInLightAndDarkThemes` 用 `tt.Find("step-039")` 断言结果行可见，返回 `{X:0 Y:0 W:0 H:0}`；换成 `step-000` 同样为零，说明结果行位于 180px `ui.Scroll` 内时 `Find` 不返回可命中的几何。最初据此判断“最后一行未渲染”是错误结论，白改了一轮。2026-11-30 鉴权布局测试在 800×640、2× 时又将尚在视口外的编辑卡片零宽高误当作布局失败；修正为先实际滚动，再检查可见几何。
- 修复 commit：`568285c`（测试改为对分页 chrome 断言几何，对行内容用 `tt.HasText`）。
- Done right: 只对模态窗口内直接布局的控件断言 X/Y/W/H 与窗口边界；滚动区内容用 `HasText`/内容断言，并单独覆盖滚动可用性。断言失败时先区分“元素不存在”“元素存在但不在视口”“元素在滚动容器内”，再改实现或测试。
- Seen 2× (2026-11-10, 2026-11-30).

**局部编辑必须确认没有顺带删掉相邻分支，编辑后立即跑该包测试与格式检查。**
- F01 开发中一次对 `classifyRunKind` 的局部替换误删了 `timeout` 分支，同一轮还出现过 Edit 遗留多余 tab；两者都由随后的编译/测试暴露，但如果只做格式化提交就会带出行为回退。
- 修复 commit：当场恢复，未进入任何提交（无独立修复 commit）。
- Done right: 编辑前把待改函数完整读一遍，替换片段只覆盖目标分支；编辑后先 `gofmt -l` 与 `go build ./...`/该包测试，再继续下一处；提交前 `git diff` 逐 hunk 复核，确认没有删除无关分支。
- Seen 2× (2026-11-10, 2026-11-10).

**改公共内部函数签名时，先枚举全部调用点并确认归属，测试调用点与生产调用点一起改。**
- F01 第二阶段给 `prepareDesktopRunner` 增加 `desktopRunnerOptions` 参数；若不先枚举，`runner_test.go`/`runner_integration_test.go` 会编译失败，或误改到其他路文件。实际三处调用点（1 生产 + 2 测试）都在本卡文件内，无需 integration patch。
- 修复 commit：`568285c`（调用点同步更新）。
- Done right: 改签名前 `grep -rn` 全仓枚举调用点，逐个确认文件归属；跨卡公共文件只出 `integration.patch`，不直接改；改完 `go build ./...` + `go vet ./...` + 相关包测试，并在报告中写明“仅本卡内接线，无公共 patch”。
- Seen 1× (2026-11-10).

**界面测试的“有像素/尺寸在范围内”断言通过，不等于画面正确；必须实际查看渲染图。**
- F03 首次实现的原生 diagram 卡片只断言“ink 像素 > 0、宽度不超过窗口”，全部通过，但实际渲染 PNG 是全宽卡片、图形缩在左上、大片空白。仅靠计数断言无法发现，查看截图后才定位；相关证据 `docs/task-results/f03-visuals/`。引入于本卡实现期间的工作区，未单独提交，故无独立引入 commit。
- 修复 commit：`8cf6a911`（本卡首个提交，含比例断言与 8 张 PNG）。
- Done right: 除计数外增加 ink 包围盒与卡片尺寸的比例断言（`inkBounds` 要求图形占卡片 70% 以上、卡片不超过窗口 60%），并实际打开 PNG 目视核对亮/暗、两档字号、窄宽窗口各一张。
- Seen 1× (2026-11-10).

**跨卡公共文件的改动只交 patch 时，依赖它的测试必须在未应用 patch 时显式 skip，并给出可执行的补丁路径。**
- F03 的 diagram 画布/预览测试依赖 `doc_live.go`/`documentation.go` 的公共 hook；若直接 `t.Fatal` 会让本卡在干净基线上红，若静默通过又会掩盖未接线。未定位单一引入 commit，属于新卡实现中的设计问题，未单独提交；证据见 `internal/desktop/doc_diagram_test.go` 的 `docDiagramWired` 门控与 skip 文本。
- 修复 commit：`8cf6a911`（本卡首个提交，门控随实现一并交付）。
- Done right: 用原子标志在安装 hook 时置位，测试在渲染两帧后检查该标志并以 “requires docs/task-results/F03-integration.patch (public … hooks)” 跳过；同时保留不依赖接线、始终运行的 painter/布局断言，避免整包测试在无 patch 时全空。
- Seen 1× (2026-11-10).

**契约、报告和产品故事板中的实现描述，必须逐条对照真实代码核对，不能按设计意图或常见布局书写。**
- F03 首版 `docs/contracts/F03-mermaid-subset.md` §7 写了并不存在的 `mermaid-error`/`mermaid-rendered` 诊断 kind 和 `doc_code.go` 改动，实际实现复用 `core.DiagMermaid` 且改动的是另外 7 个文件；照此交付会让集成人按错误文件接线。引入于本卡实现期间的工作区，未单独提交。 2026-11-11 Flova 产品故事板首稿将请求/响应臆写为左右分栏；审核 `internal/desktop/workspace.go` 后确认实际为上下分栏，已在媒体制作前发现。该错误位于在线策划稿，无引入 commit。
- 修复 commit：`8cf6a911`（本卡首个提交，契约 §7 已改为 `DiagMermaid` + 真实 7 个文件）。 2026-11-11 布局描述已在同一 Flova 项目的故事板第 2 版中修正，无产品代码修复 commit。
- Done right: 写完契约后用 `git diff --name-only` 与 `grep` 逐项核对 kind 常量、文件路径和行号换算代码，并在报告里列出 patch 的 7 个文件与行号语义（围栏起始行 + 图内行号）。 软件宣传先核对实际布局，缺少截图时标注待执行代理采集，再读回在线文档复核，不能把策划模型的描述当作界面事实。
- Seen 2× (2026-11-10, 2026-11-11).

**围栏内代码的诊断行号必须换算到文档坐标，且不能假设闭合围栏一定存在。**
- F03 在 docgen 与 core 诊断里直接使用图内行号会指向错误行；同时项目解析器的 fenced block 可能止于最后一行内容，闭合围栏可省略，按“最后一行一定是围栏”处理会吃掉真实源码行。引入于本卡实现期间的工作区，未单独提交。
- 修复 commit：`8cf6a911`（本卡首个提交，docgen 与 core patch 均换算文档坐标）。
- Done right: 用 `1 + strings.Count(src[:b.Start], "\n")`（core 用 `lineColumnAt`）加图内行号得到文档行；剥离围栏时仅在最后一行确以 ``` 或 ~~~ 开头时删除，并用真实文档样例断言 `line 22:3` 这类跨围栏行号。
- Seen 1× (2026-11-10).

**通过 `Project.Store` 直接写入文档后，必须重新打开项目再做导出预览，否则新文档不在内存索引里，容易误判为导出缺陷。**
- F03 生成离线导出工件时先 `WriteAtomic` 再 `PreviewExport`，结果输出缺少新文档，一度怀疑导出代码；实际是项目内存状态未刷新。引入与修复都在临时验收脚本内，未进仓库，无功能提交可指。
- 修复 commit：无（临时脚本改为 `core.OpenProject(p.Dir)` 后重跑，脚本已删除，未提交）。
- Done right: 先写入、再 `OpenProject` 重新加载，然后 `PreviewExport`/`RunExport`；把真实导出的 HTML/Markdown/SVG 保留为 `docs/task-results/f03-artifacts/` 证据。
- Seen 1× (2026-11-10).

**按固定前缀长度切字符串前，必须先确认长度足够；能表达“去掉前缀”的意图时用 `strings.TrimPrefix`，不要用字节切片。**
- F03 的 `internal/docgen/render.go` 中 `diagramCaption` 写成 `s.Title[len("flowchart "):]`，`Scene.Title` 若短于 10 字节（如未来非 `flowchart ` 前缀或异常场景）会 panic；当前调用路径恰好总有该前缀所以测试未暴露，属自查发现未上线缺陷；引入于本卡实现期间的工作区，未单独提交。
- 修复 commit：`8cf6a911`（本卡首个提交）。
- Done right: 改为 `strings.TrimPrefix(s.Title, "flowchart ")`，语义即“去掉前缀”，短字符串安全；改后 `gofmt -l` 干净并重跑 `go test -count=1 ./internal/docgen ./internal/diagram`（`ok 1.531s` / `ok 0.297s`）。
- Seen 1× (2026-11-10).

**全量测试出现与本卡无关的偶发失败时，既不能算作通过，也不能只重跑一次就宣布无关，要保留两次证据并说明归因依据。**
- F03 全量 `go test ./...` 首次在 `internal/core` 的 `TestWatcherStormCoalescingAndTempFileFiltering` 失败（`collections/burst.request.yaml changed on disk since it was read`），本卡未改 watcher；若直接写成“全绿”就是虚报。该 flake 的引入 commit 待定位（不在本卡范围）。
- 修复 commit：无（非本卡缺陷）；证据为 `/tmp/F03-final-tests.log` 的失败与 `/tmp/F03-core-retry.log`、`/tmp/F03-final-tests2.log` 的干净重跑。
- Done right: 报告中列出失败用例、原始错误、本卡是否触及相关代码的判断依据，以及单包重跑和第二次全量（23 包全 ok）的结果，不隐藏失败。
- Seen 1× (2026-11-10).

**测试和文档核对断言必须对照实际输出规则，不能凭“应该长这样”的直觉写期望值。**
- F04（`cc/F04-sdk`，共同基线 `08eb3d66`）`model_test.go` 的 `TestCJKModelAndFieldNames` 对可选字段断言 `"类型 string"`，而 Go 后端对非必填字段渲染为 `Optional[string]`；测试首次运行即失败，需回头核对 `goPropertyType` 才定位，浪费一轮验证。详见 `docs/task-results/F04.md`。 2026-11-11 临时核对 Flova 故事板时用“请求在上”字面子串匹配实际的“请求编辑在上”，造成断言误报；这是核对脚本错误，不能据此判定故事板布局错误。2026-11-30 标题栏缩放测试初版将自然字体行框误认为连续精确缩放量，Linux Pango hinted metrics 会取整，导致 0.1 DIP 断言失败。
- 修复 commit：`0859b95`（F04 本卡提交，修正与报告同次提交）。 2026-11-11 临时核对脚本按语义容纳等价描述，无独立修复 commit。
- Done right: 写断言前先读后端映射函数（本例 `goPropertyType`/`tsType`），按必填/可空/可选三种组合各取一个真实样例；断言可执行的最小片段（`名称 string`、`类型 Optional[string]`、`fields["类型"]`）而不是整段文本。 自然语言文档核对必要事实和语义，避免无关措辞差异触发失败。标题栏明确设置 `FixedLineHeight` 和文本容器高度后对固定行框作精确断言，不以放宽几何容差掩盖排版差异；相关修改随本次标题栏提交。
- Seen 3× (2026-11-10, 2026-11-11, 2026-11-30).

**本机 PATH 上的工具链版本不满足生成物要求时，测试必须明确 skip 并说明“未执行”，不能报失败也不能报通过。**
- F04 中 `TestTypeScriptTypecheckIfAvailable` 直接调用 PATH 上的 `tsc`，本机为 TypeScript 2.9.2，无法解析生成物的 `.ts` import specifier 与 `rewriteRelativeImportExtensions`；表现为编译错误，容易被误读为生成器缺陷。
- 修复 commit：`0859b95`（加入 `tsc --version` 版本闸门与 `GOREQUEST_TSC` 覆盖）。
- Done right: 先 `--version` 判定 5.7+ 门槛，低于门槛 `t.Skipf("TypeScript %s is too old (5.7+ required); type checking was not run")`；缺工具时 skip 文案写明“未运行类型检查”；交付报告同步写“仅用本地缓存 5.9.3 验证过一次，生成器不捆绑、不自动安装 TypeScript”。
- Seen 1× (2026-11-10).

**生成的文档必须引用实际实现的名字，不能按常见写法描述。**
- F04 生成的 TypeScript README 写路径参数使用 `encodeURIComponent`，而实现是自写的 `encodePathValue`（为与 Go `net/url.PathEscape` 逐字节对齐）；文档与代码不一致会让使用者按错误语义排查。
- 修复 commit：`0859b95`（修正生成 README 文案并纳入生成测试断言）。
- Done right: 生成 README 的每个行为描述都对应一个被测试覆盖的标识符；改名或替换实现时同步改文案，并把该文案纳入生成测试的 `strings.Contains` 断言集合。
- Seen 1× (2026-11-10).

**新增 i18n 字段必须同一提交内补齐全部语言字面量，并靠反射测试兜住遗漏。**
- F02 的 WebSocket 脚本工作区一次性给 `wsWorkspaceMessages` 增加 32 个字段，只改了结构体就继续接线，`wsWorkspaceMessagesEn/Zh` 留空；若不补齐，`TestWSWorkspaceMessagesCoverEveryField` 会直接失败，界面也会出现空白标签。
- 修复 commit：`9db46f1`（F02交付，F02 脚本工作区），未单独拆分修复 commit。
- Done right: 加字段时立即补 EN/ZH 两份字面量并跑 `go test ./internal/desktop -run TestWSWorkspaceMessagesCoverEveryField`；反射测试是最后一道闸，不能等 UI 接线完成才发现。
- Seen 1× (2026-11-10).

**新增 UI 分区必须同时接线标签、分区 case 和上下两栏路由，否则功能实际不可达。**
- F02 实现了 `wsPlanSection`/`wsPlanResultPane` 全套渲染，却没有第四个 tab 标签、没有 `wsConfigSection` 分支、下方面板也未按分区切换；编译和单测都通过，但用户永远看不到脚本入口，等于未交付。
- 修复 commit：`9db46f1`（F02交付，`websocket_ui.go` 三处接线），未单独拆分修复 commit。
- Done right: 新分区落地时按“标签 → 分区渲染 → 上下两栏路由”三处清单逐项核对，并写 `ui.NewTester` 测试断言该分区可见且手动面板被替换；只测纯函数渲染不足以证明入口可达。
- Seen 1× (2026-11-10).

**调用依赖 entry 作用域的解析前，必须显式检查 `tab.Entry == nil`。**
- `wsPlanRun` 直接调用 `core.Project.ResolveVars(tab.Entry, …)`，而 `ResolveVars` 会解引用 `entry.CollectionVars`；未挂接请求的 tab 会 panic，而不是给出可读错误。
- 修复 commit：`9db46f1`（F02交付，`websocket_plan.go` 的 nil-entry 守卫），未单独拆分修复 commit。
- Done right: 在获取路径/项目检查之后立即守卫 `tab.Entry == nil` 并返回用户可读错误；测试用一个只设置 `Owner` 的 `&Tab{}` 断言走错误分支而非崩溃。
- Seen 1× (2026-11-10).

**给标签/徽标并行数组插入分区时，必须同步移动徽标下标或改为按标签推导，不能用旧下标。**
- F02 在 GraphQL 工作区 `labels` 的索引 2 插入 Schema 分区后，`graphql_ui.go` 仍保留 `badges[2] = badgeCount(kvCount(tab.HeaderRows))`，Header 数量徽标因此渲染到 Schema 标签上；编译、vet 和既有测试都不会发现，因为徽标是纯视觉输出。`git show HEAD:` 证实基线四标签版本中 Headers 就在索引 2，是本卡插入分区引入的回归。
- 修复 commit：`9db46f1`（F02交付，`graphql_ui.go` 改为 `badges[3]` 并加注释、`graphql.go` 的 section 注释同步改为五分区），未单独拆分修复 commit。
- Done right: 插入/删除分区后同时核对标签数组、分区 case、上下栏路由和徽标下标四处；`uikit.UnderlineTabs` 的下标与标签并行，最好按标签值或常量推导而非硬编码；至少用 `ui.NewTester` 断言徽标出现在预期分区。
- Seen 1× (2026-11-10).

**异步启动的 UI 动作，测试必须用真实完成信号同步，不能假设调用返回后状态已就绪。**
- 新增 `websocket_plan_test.go` 时，`wsPlanRun` 在 goroutine 内连接，测试却在其后同步断言 `running`，必然失败；取消测试还错误断言失败步为 1，实际取消发生在尚未连接完成时，首个适用守卫/步骤才是事实。
- 修复 commit：`9db46f1`（F02交付，测试以服务器握手 `accepted` 信号为同步点），未单独拆分修复 commit。
- Done right: 用测试服务器握手/回显信号或 `waitWS` 等待真实状态变化，不用 sleep 也不假设同步完成；断言按实际执行顺序取“最后一个已执行步骤”，并核对 `FailedStep` 与 `len(res.Steps)-1` 一致。
- Seen 1× (2026-11-10).

**给协议适配器设计前，必须先核对端口结构体实际透出的上下文，不能假设从 Plan 推断。**
- F02 第二阶段设计 Runner 适配器时发现 `runner.ProtocolRequest` 只含 `{StepID, Entry, Plan, ExecuteOptions, Redactor}`，没有计划文件路径、也没有变量表；若想当然“从 Plan 取步骤与模板值”，计划的 send/await 步骤和 `{{var}}` 模板都无处而来，适配器会变成不可用的假接线。端口设计 `e3ba1c4` 即如此，无单一回归 commit。
- 修复 commit：`9db46f1`（F02交付，新增 `internal/protocolrun/planref.go` 用请求扩展 `Extensions["wsPlan"]` 携带计划引用；接线补丁提出 `Variables map[string]string` 的最小端口扩展）。
- Done right: 设计 adapter 前先读端口源码，把所需上下文分成“端口已透出 / 需最小端口扩展 / 可用 Extensions 兼容入口绕过”三类；能走扩展的就不动冻结端口，必须动端口的在 patch 里给出最小改动与理由，并临时应用端口验证编译后再撤回。
- Seen 1× (2026-11-10).

**模块编译通过不代表产品可达，跨卡接口必须以真实端到端路径验收。**
- F01 `e3ba1c4`/`568285c` 与 F02 `9db46f1` 分别交付端口/协议模块，但变量没有透传、桌面没有装配适配器，Suite仍只选HTTP；F03 `8cf6a91` 的画布和诊断也依赖未应用的公共patch。只合并来源会留下“有模块无入口”的功能缺口。
- 修复 commit：`c1f17ce`（Mermaid入口）、`bd1978d`（Runner适配、Suite选择、变量/数据/依赖校验、失败事实）。
- Done right: 在集成树实际点击Schema入口，并以同一Runner跑loopback GraphQL/WS；检查业务errors、失败close码、报告JSON与未知计划/本机路径拒绝，不能仅测试fake port或适配器能编译。
- Seen 1× (2026-11-10).

**新后台操作必须随所属标签和窗口关闭取消，并阻止旧代际回写。**
- F02 `9db46f1` 的订阅/Introspection有启动和按钮取消，但未接removeTab/cancelAllRequests；Introspection worker还读取UI状态，关闭或修改界面可能留下连接或产生旧结果回写。
- 修复 commit：`bd1978d`。
- Done right: 共用gqlTeardownTab取消所有操作，在UI线程冻结计划/网络/鉴权输入，worker只执行冻结值，回写校验generation；测试关闭实际标签后服务端观察到订阅和Introspection连接终止。
- Seen 1× (2026-11-10).

**保存生成的Schema必须保护已有手写文件，不能直接WriteAtomic覆盖固定文件名。**
- F02 `9db46f1` 将Introspection固定写入schemas/introspected.graphql，第二次保存可能覆盖用户已有Schema；原子写保证写入完整，不代表允许覆盖。
- 修复 commit：`bd1978d`。
- Done right: 选择未占用目标并以SaveChecked空基线创建；UI点击保存回归先放置手写文件，断言其字节不变且新引用指向另一个文件。
- Seen 1× (2026-11-10).

**SDK类型必须忠实表达契约，不能用可声明但无法正确赋值的交叉类型掩盖不支持项。**
- F04 `0859b95` 将命名字段与受约束additionalProperties输出为TypeScript Record交集；索引签名也约束命名字段，可能令合法JSON无法赋值，或让实现者被迫放宽类型。
- 修复 commit：`bd1978d`。
- Done right: 纯map和unknown开放对象照常生成；TypeScript对“命名字段+受约束额外键”明确拒绝，Go不受该限制；回归测试同时检查TS拒绝和Go仍可生成，并实跑tsc。
- Seen 1× (2026-11-10).

**调用已有接口前也要核实参数类型，不能凭变量名猜测签名。**
- 本次集成未提交编辑中，将Plan误传给buildExecuteOptionsForTab的AuthScheme参数，编译立即失败；没有进入来源或功能提交。2026-11-30 标题栏开发又误把整数颜色传给要求字符串的 `ui.Hex`，定向编译立即失败，错误调用未进入功能提交。本轮鉴权界面重构又误将已存在的 `AuthSchemeReferences` 写成不存在的 `IdentityReferences`，定向编译失败，随后按声明修正。2026-11-30 批量菜单回归测试又臆写了不存在的 `SaveCollectionVars`，编译失败；改为测试 fixture 中设置已读取的 collection 结构，不为测试发明产品 API。2026-12-01 UI Audit 又臆用了 `TextLayout.Width()`，定向编译拒绝后读取声明，改为实际 `Size()` 返回值。
- 修复 commit：`bd1978d`（改为解析并传入实际有效AuthScheme）；2026-11-30 修正为 `ui.Hex("#101010")` 等字符串参数，对应 `688ae71`（本次功能提交）。
- Done right: 修改调用前读取声明与相邻调用点，随后立即编译最小相关包；静态类型错误在继续组合验证前解决，不把失败输出掩盖为通过。
- Seen 5× (2026-11-10, 2026-11-30, 2026-11-30, 2026-11-30, 2026-12-01).

**HTTP取消测试的服务端必须先消费请求体，再观察断连，并在失败时清理连接。**
- 本次集成临时TestFormal4CloseCancelsIntrospection的handler未读POST正文就等待Context.Done，出现取消断言失败并在Server.Close阻塞，最终30秒测试超时；这是测试夹具错误，不是据此证明产品取消失败。
- 修复 commit：`bd1978d`（夹具读完正文，补CloseClientConnections兜底；订阅/取消专项随后通过）。
- Done right: 用io.Copy(io.Discard,r.Body)读完请求，再通过明确channel观察服务端Context取消；有独立超时和连接清理，保留首次失败及修正后的证据。
- Seen 1× (2026-11-10).

**全局界面缓存不能以强指针永久持有已关闭的文档状态。**
- F03 `8cf6a91` 使用全局 map 以文档状态指针作键缓存图表；即使关闭文档，map 仍持有其状态，清理回调不能正常释放该对象。
- 修复 commit：`bd1978d`（改用 weak.Pointer 键并由 runtime.AddCleanup 清理）。
- Done right: 缓存不拥有界面对象生命周期，使用弱引用或显式关闭移除，检查清理回调本身也不捕获强引用。
- Seen 1× (2026-11-10).

**Flova 上传缺少项目上下文时，必须显式指定已核实的 API 版本。**
- 2026-11-11 GoRequest 产品短片策划任务（无引入 commit）：按 Flova Skill 示例直接执行 `flova upload <logo>`，CLI v0.0.16 返回 `config_error`；账号默认偏好无法判定上传对象的协议版本，导致本轮素材上传中断。
- 修复 commit：无（本机 CLI 调用修正，未修改产品代码）；核对新建项目返回 `version: 3` 及 `flova upload --help` 后，使用 `--api-version v3` 上传，实际返回 `code: 0`。
- Done right: 先确认目标项目协议，再用 CLI 当前支持的版本或项目参数上传，成功后才将原始上传结果传给同一项目的 `flova run --file-from`；不改写结果中的 `api_version`，不把上传令牌或签名 URL 写入仓库。
- Seen 1× (2026-11-11).

**原生界面素材可由应用自身快照接口导出，但必须与桌面录屏和实机交互验收明确区分。**
- 2026-11-11 产品短片取材排障（无引入 commit）：当前宿主的屏幕录制、辅助功能预检均返回 false，外部桌面录屏不可用；需要取得实际产品界面，同时保护用户正在运行的窗口、配置与未提交数据。
- 修复 commit：无（隔离临时源码副本中的取材工具，未修改产品代码）；在独立原生窗口调用 MyGo v0.7.4 `Window.CapturePage()`，导出当前界面场景的 6 张 2800×1640 PNG，并实际查看请求、文档、Runner、Diff 画面。素材及取材源码保留在 `/private/tmp/flova-gorequest-production-20261111/`。
- Done right: 从已提交代码建立临时副本，独立创建演示项目与本地状态，不改 HOME 或用户配置；通过产品实际发送和 Runner 入口取得 HTTP 200、3 步通过的结果，再导出自身窗口场景。该接口按 `ui/window.go` 的当前 scene 栅格化输出，必须称为原生界面快照，不能声称取得了桌面录屏或真实键鼠/IME 验收证据。
- Seen 1× (2026-11-11).

**要求保留原版 Logo 时，应直接合成原始文件，不能把参考图生成当成原样使用。**
- 2026-11-11 Flova 产品短片生产轮（无引入 commit）：已明确要求原样使用 Logo，服务仍用参考图生成片尾，并在终态结果中承认没有直接放置源文件；若直接交付会违反品牌保真要求。问题在正式导出前发现。
- 修复 commit：无（素材和在线时间线修正）；从原始 PNG 等比合成确定性品牌卡 `07-original-logo-endcard.png`，原 Logo SHA-256 仍为 `fc29afc1ac3a8c1eb36227b9c18a7d1ab53ba1bdbcf868978aa67b018ac5e206`；Flova 已返回 26–30 秒改为直接使用该图、移除模型生成片尾。最终成片已截帧目视核对，片尾与原卡的 SSIM 为 0.993419（导出另含平台水印）。
- Done right: “作为参考图生成”不等于使用原始图像；原 Logo 只做等比放置，品牌名和地址用确定性排版，再上传为最终画面素材并禁止再次重绘；检查实际时间线引用，导出后核对末帧，不能把服务自述保真当成完整验收。
- Seen 1× (2026-11-11).

**Flova 缺少连续变换能力时，应预渲染真实界面运动素材，再交回同一个 Composition 剪辑。**
- 2026-11-11 产品短片生产轮（无引入 commit）：Flova 将缓慢推近实现为多个静态裁切片段硬切；后续核实当前时间线只有固定位置/缩放，没有关键帧，不能把这种效果称为平滑运镜。首稿尚未交付。
- 修复 commit：无（临时取材流程修正）；由原生 PNG 预渲染 7 段连续推近/平移 MP4，实际验证 H.264、1920×1080、30fps、无音轨及逐段精确时长，并抽帧查看响应和 Diff；已在原 Composition 替换 4–26 秒；最终导出采样确认工作台镜头帧持续变化，成片完整解码通过：视频为 1080p30，视频与音频时长均为 30.000 秒。
- Done right: 将本地预渲染限定为真实界面源素材，保留唯一的 Flova 项目和 Composition；按已批准分镜映射到 4–26 秒，保留已有旁白、音乐与片尾，不重画 UI、不让用户代替代理制作素材；最终仍由 Flova 装配和导出，检查视频资源实际播放且没有退回静态裁切。
- Seen 1× (2026-11-11).

**Flova 导出状态查询发生传输错误时，应恢复原任务，不能把本地退出当作渲染失败。**
- 2026-11-11 产品短片导出（无引入 commit）：聚合 CLI 在查询 `export_status` 时遇到 `unexpected EOF` 并退出 4；返回 `terminal: false`，真实传输中断原因待查，不能据此编造后端渲染失败结论或重复创建导出。
- 修复 commit：无（运行恢复）；按返回的 `retry_status` 查询原 task ID，实际得到 `code: 0`、`terminal: true`、`status: done` 和可用导出地址；随后下载最终 MP4，完整解码、900 帧、1920×1080、30fps 与双声道 AAC 校验通过。
- Done right: 保留 project、timeline、task ID 和原始 JSON 结果；原聚合进程退出后，才用返回的同任务恢复命令检查，成功后只在内存解析签名地址并下载，不在消息或仓库暴露地址；最终文件存在且通过核验才算交付。
- Seen 1× (2026-11-11).

**高倍率设置页必须在最小窗口验证实际点击和滚动，不能以 Find 命中代替可达性。**
- 2026-11-30 外观缩放开发的未提交初版中，`560×360` 窗口的 2× 缩放只剩 `280×180` 逻辑尺寸，原设置页标题、分类选择与底部按钮把内容滚动区压到零高度；初版测试只检查 `Find` 的水平位置而未识别裁剪，强化真实交互测试后发现。2026-12-01 对 `9c51cb2` 基线的离线验图又发现，compact模式仍按旧shell预算设置高度，固定分类选择使2×UI20的正文越出新版Modal底部；几何/完成点击通过也未检出这一视觉越界。2026-12-17 用户反馈设置项错位、突出：`73a0c26` 的外层 Wrap 不能拆开 `4aaf85e` 的长重定向分段控件，多个独立固定宽度的输入也无法对齐；旧用例只检查部分标签，漏掉了裁剪后的零宽控件。
- 修复 commit：`688ae71`（本次功能提交）；不足 280 逻辑 DIP 高时标题与“完成”共用一行、减少间距与外边距，为滚动内容保留实际视口。本次 `fix(desktop): reserve environment scroll gutters and enlarge settings` 按共享shell扣82 DIP，极小视口分类随正文滚动，实测滚到缩放菜单并展开/关闭。2026-12-17 本条所在的设置面板重构提交统一表单列与间距，标签和输入按可用宽度分行，重定向使用纵向单选。
- Done right: 全部 7 种倍率、双语言、`720×640` 和 `560×360` 窗口实际滚动后打开缩放下拉、选择 1× 并点击“完成”；点击前核对控件中心位于滚动视口内，避免误点被遮住的底层按钮；原生 raster 仅作视觉证据。标签换行后滚动距离会增加，应以完整控件进入视口为准；`TestNetworkSettingsPaneStaysInsideContent` 逐个滚到网络控件，检查卡片净空、四行超时对齐并实际选择和回读生产策略。
- Seen 3× (2026-11-30, 2026-12-01, 2026-12-17).

**同名可见文案和可访问标签不能让交互测试误点静态文本。**
- 2026-11-30 未提交的标题栏开关改为 `Switch` 时，将同名 `ui.Text` 放在带 `Label` 的开关之前，`ui.Tester.Find/Click` 按帧标签顺序命中静态文本，测试未能切换设置；不是配置保存故障。2026-12-17 设置重构初版 `LabelledBy` 改变了字号菜单的可访问名，把测试标识放到外层盒也不能保证点到菜单。
- 修复 commit：`688ae71`（本次功能提交）；先构建带可访问标签的开关，再构建同名可见文本，双语言测试实际点击并重新读取配置验证开/关。2026-12-17 本条所在的设置面板重构提交将字号标识留在菜单上，使用 `DescribedBy` 关联说明。
- Done right: 有多个同名节点时核对真实交互目标；不可仅检查 Click 未返回错误，要断言状态和持久化结果都改变，并保留 Switch 的键盘/可访问语义。菜单优先用 `AccessByRole` 定位触发器，打开后用方向键选值。
- Seen 2× (2026-11-30, 2026-12-17).

**自绘标题栏按钮应使用紧凑的固定窗口尺寸，不跟随内容缩放。**
- `688ae71` 使用 28 DIP 彩色圆形窗口按钮且随内容放大；用户在 2026-11-30 反馈过大，先要求缩小 25%，随后明确指定 24px 按钮、6px 间距，并指出标题栏控件应独立于外观缩放。
- 修复 commit：本次标题栏尺寸调整提交（哈希待提交后定位）；按 `1/c.Zoom()` 换算标题栏高度、按钮、图标、字体、边距和描边，保持窗口坐标中的 40 DIP 顶栏、24 DIP 按钮、6 DIP 间距，仍正常跟随系统 HiDPI。
- Done right: 全部 7 档缩放、双语言核对窗口坐标的固定按钮尺寸、间距、垂直居中、拖动隔离与最小化/最大化/还原/关闭；同时验证内容依旧缩放并查看实际原生视图渲染，不能只在 1× 检查。
- Seen 1× (2026-11-30).

**启动列表的选中项变化不是可重复的打开事件，成功激活后也要消费临时选择。**
- `6a94e1ad` 的项目列表通过 `Sidebar.Changed` 调用 `openSelected`，仅失败时清空选择；列表窗口隐藏后仍保留上次 ID，关闭项目返回后再点同项不会 Changed。2026-11-30 用户反馈“示例服务”无法再次打开；真实列表点击回归在第二轮稳定复现，窗口本身已正确销毁和移除。
- 修复 commit：本次项目列表重开修复提交（哈希待提交后定位）；在 `welcomeState.openRecent` 每次尝试打开前清空临时选择，共享于鼠标、键盘与右键菜单入口，不改项目状态和未保存内容。
- Done right: 用 `ui.NewTester(welcome.view)` 实际点列表，覆盖中英文与 1×/2× 连续三轮开关同项目、键盘重开、取消脏关闭后聚焦同一窗口、丢弃后重开、打开失败后恢复路径重试；只直接测 `Manager.openProject` 会绕过本次故障入口。
- Seen 1× (2026-11-30).

**标题栏要和侧栏一起检查视觉层级，避免配色混同或重复显示 Logo。**
- `392d1b0` 参考 GNOME 按钮截图时将浅色标题栏设为纯白，与右侧白色内容区连成一片，放大了灰色侧栏的割裂感；2026-11-30 用户用实际空状态截图指出问题。`0131698` 又同时在独立标题栏和侧栏添加 Logo，2026-12-17 用户反馈左上角上下重复。
- 修复 commit：`50d4b3d` 将标题栏改为 `#eeeef0`，略深于侧栏 `#f4f4f6`，内容区仍为白色，并以不占布局空间的 1 DIP 底部分隔线区分区域；同步微调圆形按钮灰阶以保留对比。本条更新所在提交移除独立标题栏的图标和间距，保留侧栏 Logo。
- Done right: 在完整工作台空状态与有内容状态检查浅/深主题、1×/2×；像素回归断言标题栏不与侧栏/内容区混同，以及浅色亮度依次为标题栏 < 侧栏 < 内容区；保留 24 DIP 按钮、6 DIP 间距和固定居中几何。`TestSeparateTitleBarLayoutAndActions` 验证标题文字从 12 DIP 左边距开始，`TestBrandChromeHeaderSettings` 验证侧栏 Logo 与设置入口。
- Seen 2× (2026-11-30, 2026-12-17).

**行内重命名的完成策略应独立于新建对话框，失焦保存不能抢回新选择。**
- `d87456a8` 的行内重命名只有 Enter 提交；`29925039` 复用了新建文件夹的 Escape 取消策略。2026-11-30 用户要求 Esc 和失焦均保存，并指出点击其他区域后编辑框仍残留；新增真实 F2/点击测试稳定复现。
- 修复 commit：本次侧栏交互提交（哈希待提交后定位）；行内 Esc 单独提交，通过稳定 Handle 在整帧结束检查失焦，保留新选中请求；无效名称和磁盘冲突保留输入及错误，不反复后台保存；新建对话框 Esc 仍取消。
- Done right: 实际 F2、输入、Esc、切请求、空白、设置、历史、IME composition/commit、磁盘冲突均测试；失败可重新聚焦修正，其他请求不能被误改；IME 注入不冒充实机候选窗验证。
- Seen 1× (2026-11-30).

**多选要按树的可见顺序建模，并将选择与打开标签分离。**
- 2026-11-30 用户指出请求树无法 Shift/Ctrl 多选；原 `collection_tree.go` 只记录单个 `ps.sel` 并在所有点击后打开请求，没有范围锚点或选中集合，非新近引入回归，单一来源 commit 未定位。
- 修复 commit：本次侧栏交互提交（哈希待提交后定位）；按根请求、展开文件夹和筛选匹配的真实绘制顺序计算范围，项目内维护选中集合/锚点，普通点击打开，Ctrl/Cmd 切换与 Shift 范围仅选择；过滤、折叠、删除失效项及外部单选同步清理。
- Done right: 真实修饰键点击断言集合及标签数，跨文件夹和项目隔离覆盖，等待行背景过渡完成后比较实际像素高亮；不能在测试时钟未推进时把动画中间帧误判为未高亮（本轮首次像素断言即因此误报）。
- Seen 1× (2026-11-30).

**管理表单的滚动内容必须有明确垂直布局与分组，确认操作要真实可达。**
- `fa7583d6` 的鉴权管理分页直接在 Scroll 下堆表单节点，分组和纵向留白不足；2026-11-30 用户截图反馈方案及文件夹鉴权界面拥挤。本轮重构初版把删除确认放到编辑器之后，旧测试 Click 命中被裁剪的节点但未执行删除；随后调整确认位置。
- 修复 commit：本次鉴权布局提交（哈希待提交后定位）；固定标题/导航与滚动内容，16 DIP 分组内边距、12 DIP 表单间距、6 DIP 标签间距、20 DIP 分组间距，六项鉴权模式改为下拉，方案编辑/引用及存储/秘密录入分组；删除确认替代编辑器而非藏在其后。
- Done right: 双语言、浅深色、800×640、1024×640 与 1280×900、1×/1.5×/2× 检查关闭和内容可达；实际选择并保存文件夹鉴权、删除引用方案、滚动点击保存、关闭清除秘密草稿；导出所有分页原生渲染逐页检查，不改 Core 鉴权或密钥迁移语义。
- Seen 1× (2026-11-30).

**多选菜单的操作集合必须与高亮集合一致，不能只给单条操作套多选外观。**
- `9bfc9dc` 只补了 Ctrl/Shift 选择与高亮，右键菜单仍捕获单条 RequestEntry；2026-11-30 用户指出多选仍显示重命名，复制/移动只对右键项生效。同一遗漏还影响跨工作区传输和删除。
- 修复 commit：本条所在的 `fix(desktop): apply tree menu actions to selected requests` 功能提交；右键选中项保留集合，右键未选中项切回单选；多选隐藏重命名并阻止 F2，复制/移动/传输/删除使用完整集合，删除统一撤销；所有成员预检、ChangeSet 分组提交，避免后项冲突留下前项结果。
- Done right: 真实 Ctrl 多选→右键→点击复制/移动子菜单/跨工作区预览确认/删除→整组撤销；再检查重载磁盘、非选中项、目标路径/ID 冲突、外部修改、秘密阻断、脏标签和预览期间改变选择。仅断言选中 map 或逐项循环单条动作，不能验收批量操作；直接打开预览的测试要先关闭夹具遗留右键菜单，否则菜单遮罩会吞掉 Cancel 点击（本轮首次取消测试即因此误报）；`Tester.Find` 返回窗口坐标，不要再除缩放比例后比较（本轮 2× 可达性初测的误报原因）。
- Seen 1× (2026-11-30).

**请求配置应使用检查器密度，地址栏边界既要可辨也要留白。**
- `f25acd1a` 的正文类型与来源分别占用大号分段控件一行，`23435ad6` 加强 Method/URL 边界时采用贯穿 40 DIP 的分隔线，`9501ec33` 的 URL 灰底没有与分隔线留间距；2026-11-30 用户截图指出配置过大、箭头紧挨 Method 文字及 URL 灰底贴线，挤占正文空间。
- 修复 commit：本条所在的 `style(desktop): compact body controls and refine request URL bar` 功能提交；按用户确认的方向将正文类型收敛为 28 DIP 下拉、来源为 28 DIP 分段控件，宽屏同行窄屏按组换行；Method 箭头距右 12 DIP，分隔线 24 DIP 居中，URL 灰底距线 8 DIP，不改变全局 NativeSegmented 或状态边框语义。
- Done right: 真实类型菜单/来源点击与键盘导航后断言草稿、保存重载和原有发送端到端结果；覆盖双语言、浅深色、1×/1.3×/1.5×/2×、常规及长自定义 Method 的几何/原生渲染。菜单交互测试窗口要容纳所测弹层，本轮首次仅 300 DIP 高的夹具在缩放下将屏外 PATCH 项误测为控件失效，改用足够窗口且继续检查目标几何。
- Seen 1× (2026-11-30).

**侧栏滚动提示不能复用内容区底色的磨砂色带。**
- `1a43c8a3` 在灰色侧栏上下叠加 18 DIP 的 `glass.ScrollEdge{Hard: true, Background: p.BG}`，实际重放白色内容区并额外调亮；2026-11-30 用户滚动截图显示列表与设置之间出现白条，真实树滚动像素回归在浅/深色、1×/1.3×/2× 均复现底色偏移。
- 修复 commit：本条所在的 `fix(desktop): remove contrasting sidebar scroll bands` 功能提交；去除磨砂色带，以中性 1 DIP hairline 提示上下溢出，不占布局、不遮挡列表、不拦截输入，并保留已有滚动状态与淡入淡出。
- Done right: 用真实滚轮到顶部/中间/底部/返回顶部、过滤为不溢出列表；采样侧栏空白 gutter 在上下 18 DIP 范围与 `p.Sidebar` 完全一致，同时检查边界提示显隐、pointer pass-through、设置入口和空闲不持续重绘；导出实际原生树渲染，而非仅测 ScrollState 数值。
- Seen 1× (2026-11-30).

**增加外观项后必须回归小窗口滚动可达性，不能只验证新增控件。**
- 本轮本机字体配置未提交初版，将字体分组插到缩放设置前方，已有 `TestAppearanceNativePreviews` 在 560×360、1.1× 下复现缩放菜单触发区域被裁剪，无法实际展开；尚未进入功能提交。
- 修复 commit：本条所在的 `feat(desktop): configure installed UI and code fonts` 功能提交；保留外观/缩放/标题栏的既有顺序，字体分组追加其后；界面/代码字体从 MyGo `FontFamilies` 枚举、可搜索选择且写入设备配置，缺失字体回退但保留原选择，不修改项目文件。
- Done right: 先读取实际字体枚举、Theme、editor.Font 和 Combobox 接口；真实搜索/键盘选择/默认恢复/失焦不提交/写盘失败回滚，双语言 560×360、1×/1.3×/2× 滚动选字体及关闭设置；多窗口即时失效、缓存正文/响应/协议/文档/冲突编辑器原位更新，断言草稿/光标/撤销历史，不只在菜单显示字体名。
- Seen 1× (2026-11-30).

**紧凑头部预览必须与实际发送默认值一致，布局收拢不能只有视觉开关。**
- `8804db3e` 的头部表单将四个自动头部固定展开，旧 `autoHeadersFor` 还用 `BodyText` 估长度、显示 gzip 而实际执行层发 gzip/deflate；2026-11-30 用户指出编辑空间不足及 Value 列宽不齐，后者根因是已填行的原生删除按钮与空白行 28 DIP 占位不等宽。本轮侧栏省略初版添加自定义 Label 覆盖了请求名的可访问名称，真实点击测试立即失败，移除覆盖后恢复。
- 修复 commit：本条所在的 `feat(desktop): refine UI text sidebar labels and header controls` 功能提交；自动头部改为含默认选中总开关的 28 DIP 汇总入口与独立弹窗，可选默认值端到端禁用、Host 保持必需、显式头部优先、YAML 保存和重定向跟随；表格删除/空白占位同宽，长请求名单行省略并悬停完整名称和地址；界面字号不复用整体缩放或代码字号。
- Done right: 真实悬停/文本省略、字体选择、自动头部复选和弹窗关闭，断言 Value 列几何与已填/空白行一致；本地服务检查 UA/encoding/长度、307 重定向、空正文分帧、保存重载、显式覆盖及缺失凭据不泄露；字号测试比较文字宽度而非固定 40 DIP 标签栏高度，2× 表格测试先区分滚动裁剪与控件缺失（本轮两次夹具初测误报均按此修正）。
- Seen 1× (2026-11-30).

**小字号侧栏名称不应靠加粗区分选中，字体回归要检查真实的中英文混排。**
- 侧栏原有 `drawTreeLabel`/文件夹/文档行使用 500 字重、选中升到 600（请求行来源 `90eed272`，文件夹/文档行来源待定位）；`44312eb` 增加本机字体选择后，2026-11-30 用户使用 Noto Sans CJK SC 反馈英文名称字母拥挤。相同字号的 Text/RichText 及系统 Pango 对照未发现富文本独有的字距差异，常规字重对比明显舒展；不能据此误称字体未生效、假粗体或连字错误。
- 修复 commit：本条所在的 `fix(desktop): use regular weight for sidebar names` 功能提交；名称统一 400 字重，选择用既有背景表达，保留用户字体、自然字距、搜索高亮与省略；不替换英文字体、不全局关闭 kerning/连字。
- Done right: 用用户示例英文名及中英文混排导出浅/深色、1×/1.3×/2× 原生图；真实请求行与 regular Text 逐像素对照，覆盖选中前后及 11/14/18 界面字号，再回归点击、多选、重命名和悬停。测试夹具必须使用 `req:` 选择键、初始化多选 map，并在 NewRequest 重建树后重新取文件夹快照；本轮夹具初稿曾因旧快照/错误选择键和参考背景导致误报，并曾漏调 SetZoom 而只增大预览画布；修正并验证真实缩放后才用于验收。
- Seen 1× (2026-11-30).

**行内重命名必须处理完整退出路径，紧凑输入框要用真实字行和内边距验收。**
- `336e233a` 的标签重命名仅处理 Enter/Esc，点击外部后仍留在编辑态；`2fda3fad` 将 TextInput 固定为 24 DIP，却保留默认上下 6 DIP 内边距，使中文行框超出可见区域。`fe822318` 的 KV 行高 36 DIP、无纵向留白，输入框几乎相接；2026-11-30 用户截图同时指出这三项。
- 修复 commit：本条所在的 `fix(desktop): finish tab renames on exit and space KV rows` 功能提交；帧末以 Handle 检查失焦、外部点击及真实指针移动，只保存名称并推进 baseline/本地同步记录，不保存其他草稿；IME 组词/拖选延后，冲突保留编辑框与草稿；重命名框和 TabScroll 共同适应实际字行，KV 使用 36 DIP 输入框和 44 DIP 行高。
- Done right: 真实双击/键入/切换标签与请求/Tab/窗口失焦/指针移出，重新打开磁盘验名；比较 caret 在输入框内垂直居中，覆盖 Noto CJK、14/18/20 字号、浅深色及 1×/1.3×/2×，检查 KV 间距及 Value 同宽。不要用相对输入框坐标误判布局变化为鼠标移动；Pressed 在鼠标移出后为 false，拖选需检查 Dragged 的按住状态（本轮回归捕获并修正）；预览连续双击需推进测试时钟，避免第三/第四次点击被误当新双击。
- Seen 1× (2026-11-30).

**并排顶栏应共用高度，并把独立分隔线与底边框的厚度计入对齐。**
- `ac06595e` 的右侧 workspaceHeader 沿用 46 DIP 高度，侧栏 navHeader 为 52 DIP 后另画 1 DIP 分隔线；2026-11-30 用户截图指出两边横线不在同一水平线上。相关旧回归分别检查顶栏控件与品牌文字，未检查跨栏边界。
- 修复 commit：本条所在的 `fix(desktop): align workspace and sidebar header separators` 功能提交；共用 workbenchHeaderHeight，右侧含底边框为共享高度加 1 DIP，保留 macOS 控制区适配与原有侧栏位置，不挪动左侧列表。
- Done right: 真实 App.View 比较侧栏分隔线底边与右侧顶栏底边，覆盖全部界面缩放、14/20 字号、浅深色、独立标题栏开关及注入的原生控制区高度；断言面包屑控件居中且标签栏无重叠，再导出原生视图核对。
- Seen 1× (2026-11-30).

**自动头部预览应覆盖正文媒体类型，紧凑工具栏要同时验收窄屏换行和状态切换。**
- `5ea3809` 的自动头部弹窗只列四个传输默认字段，遗漏实际发送已有的 JSON/XML Content-Type；2026-11-30 用户反馈缺失。结果面板沿用 NativeSegmented，密度大于正文来源控件；本轮替换为 28 DIP CompactSegmented 初版又因旁边 32 DIP 图标仅正文可见导致窄屏切换时上下跳动，真实 UI03 回归捕获。
- 修复 commit：本条所在的 `feat(desktop): refine response controls and body tools` 功能提交；结果切换、格式切换及关联操作统一紧凑高度，移除参数/头部表格外框但保留单元格与行间距；正文来源后加入可撤销 JSON/XML 格式化与压缩；Content-Type 默认展示并端到端可禁用，手动头部保留，文件来源不被格式化按钮修改。
- Done right: 实际点击切换/格式化/压缩/撤销/自动头部复选并保存重载，回归无效正文不丢稿，JSON 大整数与模板原样、XML namespace/CDATA/混合内容/xml:space 保留；普通与 tracked builder、本地服务和 307 校验媒体类型及显式覆盖。窄屏状态只要求阅读顺序，不要求换行后的控件 X 大于上一行状态胶囊；工具栏新增操作后允许三行布局，但逐项检查控件可达和 payload 未被覆盖。
- Seen 1× (2026-11-30).

**复合搜索框只保留一层焦点外框，去掉表格外框后也要重验内容列的左侧锚点。**
- `be92379b` 的侧栏搜索在带边框的 Row 中嵌入默认 TextInput，聚焦时红色内框从图标后方开始，形成套框；`7ff7a6a` 去掉 KV 外框但仍保留前置拖动柄，使行复选框比自动头部总开关右移，2026-11-30 用户截图指出两项观感问题。
- 修复 commit：本条所在的 `fix(desktop): unify search focus and align header rows` 功能提交；搜索使用无装饰 TextInputBase，由外层 FocusWithin 绘制完整语义焦点边框；拖动柄移至 Value 后的操作区，表格复选框与自动头部总开关共用左锚点，表头与输入列同步对齐。
- Done right: 原生聚焦图检查图标与输入区只有一个完整外框，采样原内框位置保持同一底色，真实输入筛选/Esc 清空；14/20 字号、浅深色和 1×/1.3×/2× 验证 caret 不裁切、主/行复选框 X 相等、Key/Value 表头和已填/空白行同宽，保留键盘表格导航与拖动区域。
- Seen 1× (2026-11-30).

**原生 Linux 打包要显式声明 dlopen 依赖，并以真实 deb 内容而非仅脚本语法验收。**
- 本轮新增 build-deb.sh（无既有发布 commit）：MyGo 原生 GTK/Pango 依赖由 purego 动态加载，不能从静态 Go 程序的 ldd 输出推断“无需运行库”；初版 smoke test 又假设 go version -m 会保留 -trimpath 构建的 linker 命令，导致已注入版本的包被误报，已改查实际编译产物中的版本值。
- 修复 commit：本条所在的 `build: add native Linux deb packaging scripts` 功能提交；显式列出 GTK/Pango/Cairo/epoxy/secret/CA 依赖，无 root 私有目录构建、root-owner-group 归档、版本严格校验和预发布排序，编译失败不替换成功包；WebKit 为 MyGo 按需加载，当前原生应用不强制依赖。
- Done right: 真正打包 amd64/arm64，dpkg-deb 检查控制字段、文件路径与所有权，解包校验 launcher/icon/license，amd64 执行 -h，含空格路径与 checkout 外调用、非法参数及编译失败保留旧包；不把交叉编译成功说成已在 ARM 桌面运行或执行了系统安装。
- Seen 1× (2026-11-30).

**发布文件名的 Debian 版本转换必须只处理预发布段，不能改动 build metadata。**
- 2026-11-30 发布脚本未提交初版使用未锚定的连字符替换，把 `1.2.3+build-test` 错改为 `1.2.3+build~test`，与现有 DEB 脚本实际产物名不一致；新回归测试立即捕获，未发布。
- 修复 commit：本条所在的 `ci: release all desktop platforms through shared scripts` 功能提交；替换限定在 `+` 之前，保持 build metadata 原样。
- Done right: 同时断言 stable+build-hyphen、prerelease-hyphen+build-hyphen、非法 SemVer 和完整 12 文件集合，真实 Linux 双架构打包后核对文件名及 DEB Version。
- Seen 1× (2026-11-30).

**修改工作流须按 YAML 层级定位，不能对子串中的同名键盲目插入。**
- 2026-11-30 发布工作流未提交编辑中，用子串 `  publish:` 定位 job，误命中 workflow_dispatch 的同名 input，把 verify job 插入 inputs；立即检查完整文件头尾时发现，未提交或执行。
- 修复 commit：本条所在的 `ci: release all desktop platforms through shared scripts` 功能提交；恢复 input 并将 verify 放回 jobs，同步验证 jobs 集合及 dispatch inputs 层级。
- Done right: YAML 解析后断言 jobs、矩阵数量和权限结构，再运行 actionlint；文本替换必须锚定完整行及正确层级，不能只看局部 diff。
- Seen 1× (2026-11-30).

**给 UI 增加滚动闭包时，按完整函数结构修改，不能用近似注释/重复 switch 作为边界。**
- 2026-12-01 UI Audit 未提交初版自动包裹 OpenAPI/import-export 滚动体，误选处理变更的 switch 与另一函数的 Footer 注释，产生缺失/多余 Children 闭包；gofmt/定向编译立即拒绝，未执行或提交。
- 修复 commit：本条所在的 `style(desktop): unify UI foundations and audit tool dialogs` 功能提交；恢复完整函数结构，分别确定每个 modal 的内容/页脚边界后编译。
- Done right: 每次包裹只改一个完整函数，立刻 gofmt 与最小编译；滚动可达性再用实际 headless 点击/滚轮验证，不以文本替换成功视作实现完成。
- Seen 1× (2026-12-01).

**同一行的混合字体对齐测试应比较居中线或 baseline，不应比较不同字体行框的顶边。**
- 2026-12-01 UI Audit 全量回归中 `TestURLVarChipsAndResolvedPreviewShareOneRow` 偶发失败：UI 行框 17 DIP 与 monospace 行框 14 DIP，Y 差 1.5 但中心均相同；基线副本及当前代码单独重跑均通过，表明测试依赖同进程字体度量状态，未查明底层缓存影响的完整原因。
- 修复 commit：本条所在的 `style(desktop): unify UI foundations and audit tool dialogs` 功能提交；same-row 用例按 Center 行的实际语义比较行框中心，不放宽 1 DIP 容差，不改产品字体去迁就测试。
- Done right: 读取失败几何并计算中心，核对 ui.Row 的 AlignItems，既保留单独重跑结果，也重跑全量；不把未改动字体缓存的假设当成已确认根因。
- Seen 1× (2026-12-01).

**同组控件必须共用显式且足够大的字号相关高度，MinHeight 不能保证主次按钮等高。**
- 2026-12-01 UI Audit 第一轮以 `MinHeight(max(32, 字号+16))` 统一主次按钮；全量用例在 UI20 捕获次按钮自然行高38、主按钮36，最小值未约束实际高度，字体度量缓存影响让单测独立通过却组合失败。
- 修复 commit：本条所在的 `style(desktop): unify UI foundations and audit tool dialogs` 功能提交；为输入、主次按钮与表单分段统一 `Height`，按 `max(32, ceil((1.5×角色字号+12)/4)×4)` 为自然行框保留余量；代码/紧凑工具栏/窗口控件各自独立。
- Done right: 在同一 Row 实测三类控件与 FormSegmented 的高度/中心，并覆盖11/14/20字号、1/1.5/2缩放；实看高字号截图，关闭必须真实点击后消失，滚动必须保留可用视口，不能只靠 Find 非零几何。
- Seen 1× (2026-12-01).

**多列弹窗的滚动子区域必须受内容高度约束并裁剪，不能让长表单覆盖固定标题/页脚。**
- 2026-12-01 UI Audit 的 Suite 窄屏自适应改造在较宽2×视口遗漏右侧 scroll 的 FillHeight/Clip，内容向上覆盖标题与关闭按钮；真实点击消失断言失败，原尺寸PNG确认覆盖，不是保存逻辑失败。
- 修复 commit：本条所在的 `style(desktop): unify UI foundations and audit tool dialogs` 功能提交；约束多列行与滚动子区并 Clip，窄视口改纵向导航和表单，关闭/保存保持在滚动区外。
- Done right: 同时查看宽/窄2×UI20原图，实点关闭后判定消失或真实进入丢弃确认，不能只以找到按钮坐标或修改关态方法掩盖遮挡。
- Seen 1× (2026-12-01).

**可换行表单变高后，预览/确认等主要动作必须独立在滚动区外，且窄高视口的导航也要可滚动。**
- 2026-12-01 UI Audit 将 OpenAPI 选项改为可换行后，三路同步回归稳定失败：Stage Preview 被挤出内容视口，Click 未真正生成计划（ImportErr为空）；不是同步数据逻辑故障。
- 修复 commit：本条所在的 `style(desktop): unify UI foundations and audit tool dialogs` 功能提交；抽出同一套 OpenAPI actions 固定于页脚，保留显式预览/确认/禁用语义；小高度下导航随主体滚动，留出实际内容视口。
- Done right: 实际点击 Stage→Confirm 后断言计划/磁盘更新，2×UI20验证关闭与可用滚动区；不能靠滚动测试夹具掩盖必要操作长期隐藏或把失败归因于业务随机性。
- Seen 1× (2026-12-01).


**悬浮滚动条必须在内容内预留命中通道，嵌套滚动区要分别验收。**
- `9c51cb2` 环境编辑外层长表单改为滚动后未预留右侧通道，内层变量表也无通道；2026-12-01 用户反馈滚动条压住页面元素。MyGo的滚动条在viewport右侧覆盖绘制，6 DIP thumb外还有命中范围与拖动加宽，单测只检查footer可达未覆盖横向净空。
- 修复 commit：本条所在的 `fix(desktop): reserve environment scroll gutters and enlarge settings` 功能提交；内外层内容各留16 DIP，变量表头与表体同步扣宽，保留固定页脚。
- Done right: 用足够多的合成变量/密钥名称触发两层滚动，按viewport右边缘断言完整操作按钮的净空，实际滚动并删除两类行，同时检查浅深色、1×/1.3×/2×UI20原图；不能以隐藏滚动条或仅改其颜色代替避让。
- Seen 1× (2026-12-01).

**品牌更名必须区分新生成标识与原版持久格式，兼容分支不能再被批量替换覆盖。**
- 2026-12-01 GoTo 更名的未提交实现先将 `os.Stat` 改成 `LocateProjectDir`，却仍以 `os.IsNotExist` 判断其格式错误，导致个人工作区首次创建在全量回归失败；后续替换文档标记时又覆盖了刚加的旧 URI 回退，专门兼容测试立即捕获。另有临时编辑的换行字面量/不存在的 Disclosure、ExpandOptions 调用被编译拒绝，均未交付。
- 修复 commit：本条所在的 `feat: rebrand desktop as GoTo and retain upstream license notices` 功能提交；按真实接口重写缺失/已有项目判断，新增旧项目、双格式文档/便携包、环境变量优先级、原版所有权标记和离线许可回归，保留凭据命名空间。
- Done right: 更名前枚举模块/命令/发布资产及持久标识；更名后既跑新名称全量，也独立读取原版fixture，不将“新名字的测试全绿”当成旧数据可用。批量替换后逐条审查兼容常量，接口先读声明，许可证及图片字节与基线核对。
- Seen 1× (2026-12-01).

**版本和文档更新中发现额外 UI 问题时，应控制范围并同步依赖该布局的测试。**
- 2026-12-01 的 0.3.0 README 截图更新中，顺手将侧栏方法列从 42 加宽到 52，却未同步 `sidebar_typography_test.go` 的参考布局，造成回归测试失败并延长交付；用户反馈耗时过长，随后同意将该修复一并提交。未提交初版，无引入 commit。
- 修复 commit：本条所在的 0.3.0 版本与 README 更新提交；参考布局改用 `treeMethodWidth`，对应字体回归测试通过。
- Done right: 小任务先完成明确范围；额外修复须同步参考布局，截图重现测试应先确认旧实现失败、新实现通过，避免反复扩大验收。
- Seen 1× (2026-12-01).

**复用相邻控件前先核对真实 API 和尺寸常量，不按注释或名称猜测。**
- 2026-12-02 保存按钮调整的未提交初版假设存在 `Project.FolderPaths`，编译失败；另按 URL 行的 40 DIP 推测发送按钮也是 40，几何测试捕获 Send 实为 36 DIP，保存按钮再次不等高。文档补测还曾仅调用 `Advance` 而没有在程序化编辑后 `Frame`，误读旧 UI 树，显式构建帧后验收。均在交付前检出，无已提交引入版本。
- 修复 commit：本条所在的保存拆分按钮与 cURL 入口功能提交；文件夹复用现有 `folderChoices`，保存三部分共用 `uikit.SendButtonHeight`，不放宽对齐断言。
- Done right: 写调用前先查接口声明；用真实 ui.Tester 比较相邻控件 Y/H，覆盖中英文与 1×/1.3×/2×，检查浅深色 PNG；同时验证保存、另存为不覆盖原文件与导出保留未保存编辑。
- Seen 1× (2026-12-02).

**把导入改为临时标签时，必须同步区分文件生命周期和会话生命周期。**
- 2026-12-02 用户指出 cURL 导入必须先写请求文件才能调试，不符合已有保存按钮的使用流程；旧导入实现见 `8bcee42` 基线。改造的未提交初版还遗漏通用导入来源切换和窄屏固定关闭入口，全量回归发现；一处新测试误读 `Store.Read` 返回值已由编译捕获。
- 修复 commit：本条所在的 cURL 未保存调试标签功能提交；增加 Unsaved 状态，跳过文件监视与自动保存，显式保存才提升为文件；会话保留草稿，Secret 值仅留标签及本地 0600 会话，项目只存引用；补回来源切换和固定关闭按钮。
- Done right: 覆盖真实异步发送、重复导入身份/凭据隔离、首次保存保留原标签响应、自动保存不落盘、删除冲突不误报、取消/重命名/重启恢复，以及中英文和小窗口大字号弹窗；旧文件导入的原子写入/回滚测试继续保留。
- Seen 1× (2026-12-02).

**压缩响应必须分别保存传输字节和解码正文，解压失败不能丢掉可下载的数据。**
- 2026-12-02 用户反馈百度 GET 响应以二进制展示；实际抓取为 `Content-Encoding: gzip`、`Content-Type: text/html`。既有代码已有 gzip/deflate 解码，但只保留正文，不能另存真实压缩流；本轮初版漏删 bufio import 导致编译失败，新增文件名断言还误猜 HTML 保存后缀为 txt；历史隐私补测误用不存在的 loadSnapshot，改用已加载记录的 Response。均在交付前纠正。全量回归还发现对每次自定义 transport 无条件 Clone 破坏连接复用，已恢复仅自动头被禁用时 Clone；编码头由应用显式设置时 net/http 不会自动解码。用户原界面误判的具体触发条件未独立复现，不编造为已定位旧 bug。
- 修复 commit：本条所在的压缩响应预览与原始文件保存功能提交；有界保留原始字节、逆序解码多层 gzip/deflate，兼容 gzip 文件/遗漏编码标记，失败回退二进制；原始字节不进入序列化报告，脱敏副本丢弃无法安全脱敏的压缩数据。
- Done right: 真实站点用应用执行器验证，压缩下载解码后与正文逐字节比较；覆盖大小限制、损坏校验、未知编码、压缩二进制、HEAD/204/304、自定义 transport、原始/解码独立保存及窄屏菜单；原始截断必须提示，Raw 文本模式不等于传输字节。
- Seen 1× (2026-12-02).

**UI 测试应只校验被测浮层内控件的几何，不能用整窗文本越界断言代替可达性。**
- 本次历史详情重发功能的未提交初版窄窗口测试用整页文本越界断言，侧栏中宽度为 0 的离屏文本被误报为横向溢出；产品交互本身正常。
- 修复 commit：本条所在的历史详情与重发功能提交。
- Done right: 用 `tt.Find` 只检查“历史详情”标题和“重发”按钮的 X/宽度均在窗口内，再实际点击并验证发送完成。
- Seen 1× (2026-12-03).

**子进程测试必须断言 `spawnSync.error`，不能只信退出码和空输出。**
- 2026-12-03 版本号统一功能的未提交初版测试在沙箱内启动 Node 子进程时得到 `EPERM`，但 `spawnSync` 的 `status` 仍为 0、stdout 为空；仅检查 status/stdout 会误判测试环境故障。
- 修复 commit：本条所在的版本号统一功能提交。
- Done right: 先 `assert.ifError(result.error)`，再断言 status/stdout/stderr；需要子进程的发布测试在沙箱外执行。
- Seen 1× (2026-12-03).

**项目内维护和发布工具应优先沿用主语言 Go，不能仅为脚本便利引入另一套通用运行时。**
- 2026-12-03 用户在版本号统一后质疑为何要依赖 Node.js 和 `.mjs`；上一版为了复用既有发布脚本而增加 Node 版本命令，扩大了 CI、本地环境和维护依赖，且并非版本管理本身所需。
- 修复 commit：本条所在的 Go release tooling 迁移提交。
- Done right: 版本更新、六平台命名、完整性校验、TAR/ZIP 和发布上传统一由 `cmd/goto-release` 实现；删除 Node 脚本与 `setup-node`，用 `go test` 覆盖 SemVer、配置原子更新、归档和防漂移规则。
- Seen 1× (2026-12-03).

**升级 MyGo 后先核对 `ui.Tester.Menu()` 的新语义，不能再用非空判断“系统原生菜单”。**
- 2026-12-03 MyGo v0.11.1 的 `Tester.Menu()` 同时返回系统菜单和在窗口内绘制的菜单；升级初期多个旧测试把正常的主题内菜单误报成原生菜单，真实产品行为没有问题。
- 修复 commit：本条所在的 MyGo v0.11.1 升级提交。
- Done right: 用 `Context.MenuPresentation()` 断言应用窗口明确设为 `ui.PopoverMenus`，菜单交互测试以 `HasText` 与实际点击为准；独立自定义视图也显式设置呈现策略。
- Seen 1× (2026-12-03).

**在 UI 测试中点击块级标签时，必须保证标签中心真的命中其输入处理器。**
- 2026-12-03 升级 MyGo v0.11.1 后，代码块外层标签的中心落在头部/留白，文档测试仍按旧版宽松命中规则点击，出现“not the input target”；这不是编辑器失效。
- 修复 commit：本条所在的 MyGo v0.11.1 升级提交。
- Done right: 代码块点击 `doc-canvas-editor`，活动段落点击对应真实编辑区；先验证标签中心能到达目标处理器，再断言输入与撤销结果。
- Seen 1× (2026-12-03).

**将 SelectBase 迁到 PopoverMenuButton 时必须显式保留 Changed，并按内置菜单的起始高亮语义测试。**
- 本轮菜单迁移初版把 `Select` 改为源码内置菜单后，未在 Chosen 时标记 trigger changed，且旧测试假设指针打开后第一次 Down 会从当前项跳到下一项；实际内置菜单指针打开时无高亮，Down 先选第一项。
- 修复 commit：本条所在的菜单内置控件迁移提交。
- Done right: 选择变化时更新指针并调用 `trigger.SetChanged()`；测试覆盖 Changed、Radio/Icon、键盘、Escape、点击外部和窗口边缘翻转，`MenuIconSVG` 只栅格化一次并缓存。
- Seen 1× (2026-12-07).

**解析 cURL 必须先消耗选项所需的值，再决定是否将选项映射为请求。**
- `50ff3c05` 的未知参数分支依赖是否已找到 URL；2026-12-17 用户反馈 URL 前的 `--noproxy '*'` 使地址变成 `http://*`。用保留测试地址复现：真正地址被记为额外 URL。全局展开短参数也会改写 `--data-raw '-dfoo'` 之类的字面值。
- 修复 commit：本条所在的 cURL 兼容性修复提交；单次扫描选项与取值，区分独立 URL、组合短选项、内联值和 `--`，仅报告未应用的代理等选项，不修改设备设置。
- Done right: 先跑 `TestCURLNoProxyBeforeURL` 确认旧版失败，再用 `TestCURLArgumentBoundaries` 覆盖值为 URL、通配符、空串或以连字符开头的选项，以及缺参、多请求、正文和超时。`TestCURLDraftNoProxyExportReimportAndSend` 在本地服务核对两次发送，不能只看预览文本。
- Seen 1× (2026-12-17).

**导出 cURL 要核对实际请求，不要把 shell 引号当成 curl 选项内部的转义。**
- `50ff3c05` 的导出另行拼装数据，查询 API Key 仅写入提示，Cookie API Key 作为普通头，JSON 在序列化后插值，文本 multipart 也一律用 `-F`，可能被解释为文件。`29d4b1ee` 的文件导出还复用打开文件选择器，未隔离其他格式的路径和覆盖状态。
- 修复 commit：本条所在的 cURL 兼容性修复提交；复用 `BuildTrackedPlan`，文本字段使用 `--form-string` 或带 MIME 类型的独立引用，文件保留明确占位符；用系统保存对话框保存当前预览，私有原子写入。
- Done right: 检查导出命令和诊断中是否泄漏凭据，覆盖重复字段、特殊字符、三种 API Key 位置与边界刷新。本轮用合成数据在回环服务对比原始 curl、导出 curl 和 GoTo 的方法、路径、查询、关键头与正文，不执行用户输入的命令。新增文件曾残留未用 import，最小编译即检出；脱敏断言须使用唯一标记，不能用 `first` 这种也出现在普通提示里的词。
- Seen 1× (2026-12-17).

**Git 远端测试夹具的裸仓库 HEAD 也要与测试工作分支同名。**
- 2026-12-17 在 `2a674c5` 基线运行全量测试，`internal/gitservice` 的 `makeOrigin` 直接 `git init --bare`，未像 `initRepo` 那样指定 `main`。本机默认 `master`，克隆后 3 个拉取/推送用例稳定报 `src refspec main does not match any`；引入提交待定位。
- 修复 commit：未修改无关 Git 模块；本次仅为测试进程指定 `init.defaultBranch=main`，未更改用户或仓库配置。
- Done right: 先复跑失败用例并检查新临时仓库的 HEAD，再用 `GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=init.defaultBranch GIT_CONFIG_VALUE_0=main go test -count=1 ./internal/gitservice` 对照。后续修复夹具应显式设置裸库初始分支，不能把默认环境失败掩盖为正常通过。
- Seen 1× (2026-12-17).

**判断 cURL 引号和转义前先确认终端语法，不能把所有反引号或百分号当成同一种转义。**
- 2026-12-17 跨终端兼容初版（未提交）把 Bash 命令替换末尾的反引号加双引号误判为 PowerShell 转义，旧的命令拦截测试失败；另把 PowerShell 的 `& ` 调用符只当普通前缀、把 CMD 的 `%CD%` 和 `%DATE%` 开头当作 URL 编码，导致合法数据被拦截或导出命令可能展开变量。补测还检出了仅凭 `curl.exe` 放过双引号命令替换、单独的 `curl` 后接新命令未拦截、`%CD:~0,1%20` 带修饰符时漏判。
- 修复 commit：本条所在的跨终端 cURL 提交；根据引号状态、调用符和续行识别格式，无充分依据时保留命令替换拦截。检查换行后的参数、成对百分号及变量修饰符，不能安全表示时清空预览，禁止复制和保存。
- Done right: `TestCURLMultipartGetBasicAuthAndShellInjectionBlocking` 保留旧的反引号拦截用例；`TestCURLShellImport`、`TestCURLShellExportQuotes` 和 `FuzzCURLShellRoundTrip` 同时测合法字面量与拒绝路径。共享 JSON 断言的用例应把制表符、换行放在合法 JSON 的元素之间，而不是放入普通文本后误判类型。`TestCURLShellSelectorClearsUnsafePreview` 还要检查切换后恢复。
- Seen 1× (2026-12-17).
