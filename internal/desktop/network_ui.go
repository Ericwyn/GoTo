package desktop

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
	"github.com/Ericwyn/goto/internal/platform"
)

// networkMessages holds localized labels for the B04 Transport, Cookie Jar,
// TLS/mTLS, Proxy, and Response Inspector UI. Keeping these in network_ui.go
// avoids modifying shared internal/desktop/i18n.go in the branch; exact merge
// keys are provided in docs/task-results/B04-integration.patch and B04.md.
type networkMessages struct {
	// Toolbar & Section tabs
	CookiesSection   string
	NetworkSection   string
	TreeMode         string
	NetworkBtn       string
	OpenCookieJarBtn string
	SaveBinaryBtn    string
	CopyJSONPathBtn  string
	CopyValueBtn     string
	ExpandAllBtn     string
	CollapseAllBtn   string

	// Status bar & Size / Compression
	TransferVsBodyFmt string // %s (transfer), %s (body), %s (encoding)
	RedirectsBadgeFmt string // %d
	TLSInsecureBadge  string
	SearchCappedNote  string // %d
	TreeTruncatedNote string // %d

	// Binary Inspector
	BinaryPayloadTitle string
	BinaryInfoFmt      string // %s (mime), %s (formatted size), %s (sha256)
	BinaryPreviewLabel string

	// Cookie Jar Modal
	CookieJarTitle          string
	CookieIsolationNote     string
	CookieFilterPlaceholder string
	CookieEmptyHint         string
	CookieUpsertHeader      string
	CookieDomainPlaceholder string
	CookieNamePlaceholder   string
	CookieValuePlaceholder  string
	CookieSaveBtn           string
	CookieEditBtn           string
	CookieClearAll          string
	CookieClearedStatus     string
	ResponseCookiesHeader   string
	NoResponseCookies       string
	RevealSecret            string
	HideSecret              string

	// Network Settings Modal & Request Settings
	StageTimeoutsHeader string
	DialTimeoutLabel    string
	TLSTimeoutLabel     string
	TTFBTimeoutLabel    string
	TotalTimeoutLabel   string

	// FIX08: request-timeout discoverability (bilingual; see timeout_ui.go).
	RequestTimeoutHeader      string
	RequestTimeoutScopeHint   string
	RequestTimeoutPlaceholder string
	RequestTimeoutUnitHint    string
	TimeoutEntryHint          string
	TimeoutEffectiveFmt       string // %s (effective duration), %s (source)
	TimeoutSourceRequest      string
	TimeoutSourceDefault      string
	TimeoutSourceDeviceTotal  string
	TimeoutNoTabHint          string
	TimeoutInvalidFmt         string // %s (parse error)
	TimeoutNonPositiveFmt     string
	StageTimeoutsNote         string
	NetworkDraftsInvalidFmt   string // %s (validation error)
	RedirectHeader            string
	RedirectModeLabel         string
	RedirectFollowOpt         string
	RedirectNoneOpt           string
	RedirectSameOriginOpt     string
	MaxRedirectsLabel         string
	SendJarCookiesLabel       string
	ProxyHeader               string
	ProxyModeLabel            string
	ProxySystemOpt            string
	ProxyNoneOpt              string
	ProxyURLLabel             string
	NoProxyLabel              string
	ProxyUserLabel            string
	ProxyPassLabel            string
	ProxySecretLabel          string
	TLSHeader                 string
	UseSystemCALabel          string
	CustomCASlotLabel         string
	ClientCertSlotLabel       string
	ClientKeySlotLabel        string
	LocalPathPlaceholder      string
	LocalPathLabel            string
	SNIServerNameLabel        string
	MTLSKeyLocalOnlyNote      string
	TargetPolicyHeader        string
	ProdActionLabel           string
	ProdConfirmOpt            string
	ProdReadOnlyOpt           string
	ProdDenyOpt               string
	ProdAllowOpt              string
	HostListHint              string
	DeniedHostsLabel          string
	AllowedHostsLabel         string
	EnforceTLSVerifyLabel     string
	RequireHTTPSCredsLabel    string
	NetworkSaveHint           string

	// Response Network Trace Tab
	TraceSummaryHeader    string
	TraceTransferSize     string
	TraceDecompressedSize string
	TraceEncoding         string
	TraceRemoteAddr       string
	TraceConnReused       string
	TraceProxyUsed        string
	TraceStageDNS         string
	TraceStageConnect     string
	TraceStageTLS         string
	TraceStageWrite       string
	TraceStageTTFB        string
	TraceStageDownload    string
	TraceTLSHeader        string
	TraceRedirectsHeader  string
	TraceNoRedirects      string
	TraceStrippedBadge    string
	TraceCrossOriginBadge string
	TraceNotObserved      string
	YesLabel              string
	NoLabel               string
}

var networkMessagesZh = networkMessages{
	CookiesSection:   "Cookie",
	NetworkSection:   "网络",
	TreeMode:         "树形",
	NetworkBtn:       "网络与证书…",
	OpenCookieJarBtn: "管理项目 Cookie 罐…",
	SaveBinaryBtn:    "保存原始二进制文件…",
	CopyJSONPathBtn:  "复制路径",
	CopyValueBtn:     "复制值",
	ExpandAllBtn:     "全部展开",
	CollapseAllBtn:   "全部折叠",

	TransferVsBodyFmt: "%s 传输 · %s 解压 (%s)",
	RedirectsBadgeFmt: "%d 次重定向",
	TLSInsecureBadge:  "⚠ 已跳过 TLS 校验",
	SearchCappedNote:  "（已达上限 %d 处匹配）",
	TreeTruncatedNote: "（JSON 树已按 %d 节点上限截断显示）",

	BinaryPayloadTitle: "二进制响应载荷（已安全隔离渲染，不会损坏原始字节）",
	BinaryInfoFmt:      "类型：%s · 原始大小：%s · SHA-256：%s",
	BinaryPreviewLabel: "前 512 字节十六进制预览：",

	CookieJarTitle:          "项目隔离 Cookie 罐",
	CookieIsolationNote:     "Cookie 仅保存在当前项目内存会话中，跨项目严格隔离，绝不写入 .goto/ 仓库文件。",
	CookieFilterPlaceholder: "按域名、路径或名称筛选 Cookie…",
	CookieEmptyHint:         "当前项目 Cookie 罐为空。",
	CookieUpsertHeader:      "添加或更新 Cookie",
	CookieDomainPlaceholder: "域名 (如 api.example.com)",
	CookieNamePlaceholder:   "名称",
	CookieValuePlaceholder:  "Cookie 值",
	CookieSaveBtn:           "保存 Cookie",
	CookieEditBtn:           "编辑",
	CookieClearAll:          "清空全部",
	CookieClearedStatus:     "已清空当前项目 Cookie 罐",
	ResponseCookiesHeader:   "本次响应 Set-Cookie",
	NoResponseCookies:       "本次响应未设置 Set-Cookie 头。",
	RevealSecret:            "显示",
	HideSecret:              "隐藏",

	StageTimeoutsHeader: "阶段超时（均可随时取消）",
	DialTimeoutLabel:    "连接超时（Dial）",
	TLSTimeoutLabel:     "TLS 握手超时",
	TTFBTimeoutLabel:    "首字节超时（TTFB）",
	TotalTimeoutLabel:   "请求总超时",

	RequestTimeoutHeader:      "当前请求",
	RequestTimeoutScopeHint:   "从发送请求到接收完整响应的总时限。",
	RequestTimeoutPlaceholder: "例如 10s",
	RequestTimeoutUnitHint:    "需带单位，例如 500ms、2.5s 或 1m30s。留空使用默认值 10s。",
	TimeoutEntryHint:          "保存请求时，总超时会写入项目中的请求文件。",
	TimeoutEffectiveFmt:       "当前生效：%s（来源：%s）",
	TimeoutSourceRequest:      "本请求设置",
	TimeoutSourceDefault:      "内置默认（请求未设置）",
	TimeoutSourceDeviceTotal:  "本机网络设置的总超时（优先于请求设置）",
	TimeoutNoTabHint:          "先打开一个请求标签页，再打开设置里的「网络与证书」，即可设置该请求的总超时。",
	TimeoutInvalidFmt:         "输入无效：%s；请改成如 10s、500ms。修正并保存前不会按新值发送。",
	TimeoutNonPositiveFmt:     "超时必须为正数；0 或负数会被忽略并回退到内置默认 10s。",
	StageTimeoutsNote:         "各阶段独立计时，保存在本机 network.json 中，不随请求共享。",
	NetworkDraftsInvalidFmt:   "本机阶段超时未保存：%s。已保留上一份有效设置；请修正后重试。",
	RedirectHeader:            "重定向与 Cookie",
	RedirectModeLabel:         "重定向策略",
	RedirectFollowOpt:         "跟随重定向，跨源时移除凭据",
	RedirectNoneOpt:           "不跟随，直接返回 3xx 响应",
	RedirectSameOriginOpt:     "只跟随同源重定向",
	MaxRedirectsLabel:         "最大重定向跳数",
	SendJarCookiesLabel:       "启用项目隔离 Cookie 罐自动收发",
	ProxyHeader:               "代理",
	ProxyModeLabel:            "代理模式",
	ProxySystemOpt:            "系统代理",
	ProxyNoneOpt:              "直连",
	ProxyURLLabel:             "代理地址",
	NoProxyLabel:              "不使用代理的地址",
	ProxyUserLabel:            "代理用户名",
	ProxyPassLabel:            "密码（仅本次会话）",
	ProxySecretLabel:          "或使用钥匙串密钥名",
	TLSHeader:                 "TLS 与客户端证书",
	UseSystemCALabel:          "信任系统根证书",
	CustomCASlotLabel:         "自定义 CA 槽位",
	ClientCertSlotLabel:       "客户端证书槽位",
	ClientKeySlotLabel:        "客户端私钥槽位",
	LocalPathPlaceholder:      "输入绝对路径",
	LocalPathLabel:            "本机路径",
	SNIServerNameLabel:        "服务器名称（SNI）",
	MTLSKeyLocalOnlyNote:      "证书和私钥通过 local:<slot> 绑定到本机文件。私钥不能从共享项目加载。",
	TargetPolicyHeader:        "目标与生产环境保护",
	ProdActionLabel:           "访问生产环境时",
	ProdConfirmOpt:            "写入前确认",
	ProdReadOnlyOpt:           "只读",
	ProdDenyOpt:               "全部拒绝",
	ProdAllowOpt:              "全部允许",
	HostListHint:              "用逗号分隔域名，支持 *.example.com。允许列表留空时，仅排除禁止访问的域名。",
	DeniedHostsLabel:          "禁止访问的域名",
	AllowedHostsLabel:         "允许访问的域名",
	EnforceTLSVerifyLabel:     "强制校验 TLS 证书，不允许请求跳过校验",
	RequireHTTPSCredsLabel:    "向非回环地址发送凭据时要求 HTTPS",
	NetworkSaveHint:           "以下设置在本机生效，不写入项目。证书路径按项目绑定。",

	TraceSummaryHeader:    "传输大小与连接摘要",
	TraceTransferSize:     "网络传输字节 (Wire)",
	TraceDecompressedSize: "解压后 Body 大小",
	TraceEncoding:         "内容编码 (Content-Encoding)",
	TraceRemoteAddr:       "远端地址",
	TraceConnReused:       "连接复用",
	TraceProxyUsed:        "实际使用代理",
	TraceStageDNS:         "DNS 解析",
	TraceStageConnect:     "TCP 建连",
	TraceStageTLS:         "TLS 握手",
	TraceStageWrite:       "请求发送",
	TraceStageTTFB:        "首字节等待 (TTFB)",
	TraceStageDownload:    "响应接收",
	TraceTLSHeader:        "TLS 与证书详情",
	TraceRedirectsHeader:  "重定向逐跳审计记录",
	TraceNoRedirects:      "本次请求未发生重定向。",
	TraceStrippedBadge:    "已剥离跨源/降级敏感凭据",
	TraceCrossOriginBadge: "跨源跳转",
	TraceNotObserved:      "未触发/复用",
	YesLabel:              "是",
	NoLabel:               "否",
}

var networkMessagesEn = networkMessages{
	CookiesSection:   "Cookies",
	NetworkSection:   "Network",
	TreeMode:         "Tree",
	NetworkBtn:       "Network & TLS…",
	OpenCookieJarBtn: "Manage Project Cookie Jar…",
	SaveBinaryBtn:    "Save Raw Binary…",
	CopyJSONPathBtn:  "Copy Path",
	CopyValueBtn:     "Copy Value",
	ExpandAllBtn:     "Expand All",
	CollapseAllBtn:   "Collapse All",

	TransferVsBodyFmt: "%s wire · %s body (%s)",
	RedirectsBadgeFmt: "%d redirects",
	TLSInsecureBadge:  "⚠ TLS Verify Skipped",
	SearchCappedNote:  "(capped at %d matches)",
	TreeTruncatedNote: "(JSON tree truncated at %d nodes)",

	BinaryPayloadTitle: "Binary Response Payload (rendered safely without UTF-8 corruption)",
	BinaryInfoFmt:      "MIME: %s · Size: %s · SHA-256: %s",
	BinaryPreviewLabel: "First 512 bytes hex preview:",

	CookieJarTitle:          "Project Cookie Jar",
	CookieIsolationNote:     "Cookies are isolated to this project's session in memory and are never written to shared .goto/ files.",
	CookieFilterPlaceholder: "Filter cookies by domain, path, or name…",
	CookieEmptyHint:         "No cookies in this project's Cookie Jar.",
	CookieUpsertHeader:      "Add or Update Cookie",
	CookieDomainPlaceholder: "Domain (e.g. api.example.com)",
	CookieNamePlaceholder:   "Name",
	CookieValuePlaceholder:  "Cookie value",
	CookieSaveBtn:           "Save Cookie",
	CookieEditBtn:           "Edit",
	CookieClearAll:          "Clear All",
	CookieClearedStatus:     "Cleared project Cookie Jar",
	ResponseCookiesHeader:   "Response Set-Cookie",
	NoResponseCookies:       "No Set-Cookie headers in this response.",
	RevealSecret:            "Show",
	HideSecret:              "Hide",

	StageTimeoutsHeader: "Stage Timeouts (Cancellable)",
	DialTimeoutLabel:    "Connect timeout (Dial)",
	TLSTimeoutLabel:     "TLS handshake timeout",
	TTFBTimeoutLabel:    "First byte timeout (TTFB)",
	TotalTimeoutLabel:   "Overall Request Timeout",

	RequestTimeoutHeader:      "Current request",
	RequestTimeoutScopeHint:   "Time from sending the request to receiving the full response.",
	RequestTimeoutPlaceholder: "e.g. 10s",
	RequestTimeoutUnitHint:    "Include units, e.g. 500ms, 2.5s or 1m30s. Leave blank for the 10s default.",
	TimeoutEntryHint:          "Saving the request writes this timeout to its project file.",
	TimeoutEffectiveFmt:       "In effect now: %s (source: %s)",
	TimeoutSourceRequest:      "this request",
	TimeoutSourceDefault:      "built-in default (request has none)",
	TimeoutSourceDeviceTotal:  "device network overall timeout (overrides the request)",
	TimeoutNoTabHint:          "Open a request tab, then Settings > Network & TLS, to set that request's overall timeout.",
	TimeoutInvalidFmt:         "Invalid value: %s; use e.g. 10s or 500ms. The new value is not used until you fix and save it.",
	TimeoutNonPositiveFmt:     "Timeout must be positive; 0 or a negative value is ignored and falls back to the 10s default.",
	StageTimeoutsNote:         "These independent limits are saved in network.json on this device, not in the request.",
	NetworkDraftsInvalidFmt:   "Device stage timeouts not saved: %s. The last valid settings remain in effect; fix the value and retry.",
	RedirectHeader:            "Redirects and cookies",
	RedirectModeLabel:         "Redirect Policy",
	RedirectFollowOpt:         "Follow redirects and remove credentials across origins",
	RedirectNoneOpt:           "Do not follow; return the 3xx response",
	RedirectSameOriginOpt:     "Follow same-origin redirects only",
	MaxRedirectsLabel:         "Max Redirect Hops",
	SendJarCookiesLabel:       "Enable project-isolated Cookie Jar for requests",
	ProxyHeader:               "Proxy",
	ProxyModeLabel:            "Proxy Mode",
	ProxySystemOpt:            "System proxy",
	ProxyNoneOpt:              "Direct",
	ProxyURLLabel:             "Proxy URL",
	NoProxyLabel:              "Bypass proxy for",
	ProxyUserLabel:            "Proxy username",
	ProxyPassLabel:            "Password (session only)",
	ProxySecretLabel:          "Or use a keychain secret",
	TLSHeader:                 "TLS and client certificates",
	UseSystemCALabel:          "Trust system root certificates",
	CustomCASlotLabel:         "Custom CA slot",
	ClientCertSlotLabel:       "Client certificate slot",
	ClientKeySlotLabel:        "Client key slot",
	LocalPathPlaceholder:      "Absolute path",
	LocalPathLabel:            "Local path",
	SNIServerNameLabel:        "Server name (SNI)",
	MTLSKeyLocalOnlyNote:      "Certificates and private keys use local:<slot> bindings. Private keys cannot be loaded from a shared project.",
	TargetPolicyHeader:        "Target and production safeguards",
	ProdActionLabel:           "Production requests",
	ProdConfirmOpt:            "Confirm writes",
	ProdReadOnlyOpt:           "Read only",
	ProdDenyOpt:               "Deny all",
	ProdAllowOpt:              "Allow all",
	HostListHint:              "Separate hosts with commas. Wildcards like *.example.com are supported. Leave the allowlist blank to allow all non-denied hosts.",
	DeniedHostsLabel:          "Denied hosts",
	AllowedHostsLabel:         "Allowed hosts",
	EnforceTLSVerifyLabel:     "Require TLS certificate verification for every request",
	RequireHTTPSCredsLabel:    "Require HTTPS for credentials sent to non-loopback hosts",
	NetworkSaveHint:           "The settings below apply locally and are not shared. Certificate paths are specific to each project.",

	TraceSummaryHeader:    "Transfer Size & Connection Summary",
	TraceTransferSize:     "Wire Transfer Size",
	TraceDecompressedSize: "Decompressed Body Size",
	TraceEncoding:         "Content-Encoding",
	TraceRemoteAddr:       "Remote Address",
	TraceConnReused:       "Connection Reused",
	TraceProxyUsed:        "Proxy Used",
	TraceStageDNS:         "DNS Lookup",
	TraceStageConnect:     "TCP Connect",
	TraceStageTLS:         "TLS Handshake",
	TraceStageWrite:       "Request Write",
	TraceStageTTFB:        "Waiting (TTFB)",
	TraceStageDownload:    "Content Download",
	TraceTLSHeader:        "TLS & Certificate Security",
	TraceRedirectsHeader:  "Redirect Hop Audit Trail",
	TraceNoRedirects:      "No redirects occurred during this request.",
	TraceStrippedBadge:    "Credentials Stripped",
	TraceCrossOriginBadge: "Cross-Origin",
	TraceNotObserved:      "reused / n/a",
	YesLabel:              "Yes",
	NoLabel:               "No",
}

func (a *App) networkMsg() *networkMessages {
	if a != nil && a.mgr != nil && a.mgr.cfg != nil && parseLanguage(string(a.mgr.cfg.language())) == langEnglish {
		return &networkMessagesEn
	}
	return &networkMessagesZh
}

// projectNetworkState owns the isolated CookieJar, local NetworkStore, and UI
// modal drafts for a single projectState. It is indexed by weak.Pointer[projectState]
// with runtime.AddCleanup and holds no strong pointer back to projectState or App.
type projectNetworkState struct {
	scopeKey  string
	cookieJar *core.CookieJar
	netStore  *platform.NetworkStore
	cookieUI  *cookieModalState

	dialTimeoutDraft  string
	tlsTimeoutDraft   string
	ttfbTimeoutDraft  string
	redirectModeIdx   int // 0=follow, 1=none, 2=same_origin
	maxRedirectsDraft string
	sendCookies       bool

	proxyModeIdx     int // 0=system, 1=none, 2=http, 3=socks5
	proxyURLDraft    string
	noProxyDraft     string
	proxyUserDraft   string
	proxyPassDraft   string
	proxySecretDraft string

	useSystemCA        bool
	customCASlot       string
	customCAPath       string
	clientCertSlot     string
	clientCertPath     string
	clientKeySlot      string
	clientKeyPath      string
	sniServerNameDraft string

	prodActionIdx     int // 0=confirm, 1=allow_readonly, 2=deny, 3=allow
	deniedHostsDraft  string
	allowedHostsDraft string
	enforceTLSVerify  bool
	requireHTTPSCreds bool
	netErrMsg         string
	// timeoutErr is the inline FIX08 feedback for an invalid stage-timeout
	// draft. It is kept separate from netErrMsg (the modal-level save error) so
	// the message stays next to the field that caused it.
	timeoutErr string
}

// tabNetworkState holds per-tab response JSON tree state and optional per-tab
// network flags, bound via weak.Pointer[Tab] + runtime.AddCleanup with zero
// strong-reference maps.
type tabNetworkState struct {
	builtRespVer    int
	jsonTreeRoot    *core.JSONTreeNode
	jsonTreeTrunc   bool
	jsonTreeErr     string
	collapsedPaths  map[string]bool
	findMatchCapped bool
	policyConfirmed bool
}

var (
	projNetMu       sync.Mutex
	projNetByWeak   = map[weak.Pointer[projectState]]*projectNetworkState{}
	fallbackProjNet *projectNetworkState

	tabNetMu     sync.Mutex
	tabNetByWeak = map[weak.Pointer[Tab]]*tabNetworkState{}
)

func projectNetStateFor(ps *projectState, a *App) *projectNetworkState {
	projNetMu.Lock()
	defer projNetMu.Unlock()

	if ps == nil {
		if fallbackProjNet == nil {
			fallbackProjNet = initProjectNetworkState("default", "")
		}
		return fallbackProjNet
	}

	key := weak.Make(ps)
	if st, ok := projNetByWeak[key]; ok && st != nil {
		return st
	}

	projID := ps.name()
	scopeKey := projID
	if sc, err := platform.ProjectScopeKey(projID, ps.root); err == nil && sc != "" {
		scopeKey = sc
	}
	storePath := ""
	if a != nil && a.mgr != nil && a.mgr.cfg != nil && strings.TrimSpace(a.mgr.cfg.path) != "" {
		storePath = filepath.Join(filepath.Dir(a.mgr.cfg.path), "network.json")
	}

	st := initProjectNetworkState(scopeKey, storePath)
	projNetByWeak[key] = st
	runtime.AddCleanup(ps, func(k weak.Pointer[projectState]) {
		projNetMu.Lock()
		delete(projNetByWeak, k)
		projNetMu.Unlock()
	}, key)
	return st
}

func initProjectNetworkState(scopeKey, storePath string) *projectNetworkState {
	ns := platform.NewNetworkStore(storePath)
	dev := ns.DeviceSettings()
	st := &projectNetworkState{
		scopeKey:           scopeKey,
		cookieJar:          core.NewCookieJar(scopeKey),
		netStore:           ns,
		cookieUI:           newCookieModalState(),
		dialTimeoutDraft:   dev.Timeouts.DialTimeout.String(),
		tlsTimeoutDraft:    dev.Timeouts.TLSHandshakeTimeout.String(),
		ttfbTimeoutDraft:   dev.Timeouts.ResponseHeaderTimeout.String(),
		redirectModeIdx:    redirectModeToIdx(dev.Redirect.EffectiveMode()),
		maxRedirectsDraft:  strconv.Itoa(dev.Redirect.EffectiveMaxHops()),
		sendCookies:        true,
		proxyModeIdx:       proxyModeToIdx(dev.Proxy.EffectiveMode()),
		proxyURLDraft:      dev.Proxy.URL,
		noProxyDraft:       dev.Proxy.NoProxy,
		proxyUserDraft:     dev.Proxy.Username,
		proxyPassDraft:     dev.Proxy.Password,
		proxySecretDraft:   dev.Proxy.PasswordSecret,
		useSystemCA:        dev.TLS.SystemCAEnabled(),
		customCASlot:       strings.TrimPrefix(dev.TLS.CustomCARef, core.LocalFileRefPrefix),
		clientCertSlot:     strings.TrimPrefix(dev.TLS.ClientCertRef, core.LocalFileRefPrefix),
		clientKeySlot:      strings.TrimPrefix(dev.TLS.ClientKeyRef, core.LocalFileRefPrefix),
		sniServerNameDraft: dev.TLS.ServerName,
		prodActionIdx:      prodActionToIdx(dev.DevicePolicy.ProductionAction),
		deniedHostsDraft:   strings.Join(dev.DevicePolicy.DeniedHosts, ", "),
		allowedHostsDraft:  strings.Join(dev.DevicePolicy.AllowedHosts, ", "),
		enforceTLSVerify:   !dev.DevicePolicy.AllowInsecureTLS,
		requireHTTPSCreds:  !dev.DevicePolicy.AllowPlainHTTPWithCreds,
	}
	if st.customCASlot == "" {
		st.customCASlot = "corp_ca"
	}
	if st.clientCertSlot == "" {
		st.clientCertSlot = "client_cert"
	}
	if st.clientKeySlot == "" {
		st.clientKeySlot = "client_key"
	}
	st.customCAPath, _ = ns.ResolveCertSlot(scopeKey, st.customCASlot)
	st.clientCertPath, _ = ns.ResolveCertSlot(scopeKey, st.clientCertSlot)
	st.clientKeyPath, _ = ns.ResolveCertSlot(scopeKey, st.clientKeySlot)
	return st
}

func tabNetStateFor(tab *Tab) *tabNetworkState {
	if tab == nil {
		return &tabNetworkState{collapsedPaths: make(map[string]bool)}
	}
	tabNetMu.Lock()
	defer tabNetMu.Unlock()
	key := weak.Make(tab)
	if st, ok := tabNetByWeak[key]; ok && st != nil {
		return st
	}
	st := &tabNetworkState{
		collapsedPaths: make(map[string]bool),
	}
	tabNetByWeak[key] = st
	runtime.AddCleanup(tab, func(k weak.Pointer[Tab]) {
		tabNetMu.Lock()
		delete(tabNetByWeak, k)
		tabNetMu.Unlock()
	}, key)
	return st
}

func redirectModeToIdx(m core.RedirectMode) int {
	switch m {
	case core.RedirectNone:
		return 1
	case core.RedirectSameOriginOnly:
		return 2
	default:
		return 0
	}
}

func idxToRedirectMode(idx int) core.RedirectMode {
	switch idx {
	case 1:
		return core.RedirectNone
	case 2:
		return core.RedirectSameOriginOnly
	default:
		return core.RedirectFollow
	}
}

func proxyModeToIdx(m core.ProxyMode) int {
	switch m {
	case core.ProxyNone:
		return 1
	case core.ProxyHTTP:
		return 2
	case core.ProxySOCKS5:
		return 3
	default:
		return 0
	}
}

func idxToProxyMode(idx int) core.ProxyMode {
	switch idx {
	case 1:
		return core.ProxyNone
	case 2:
		return core.ProxyHTTP
	case 3:
		return core.ProxySOCKS5
	default:
		return core.ProxySystem
	}
}

func prodActionToIdx(a core.PolicyAction) int {
	switch a {
	case core.ActionAllowReadOnly:
		return 1
	case core.ActionDeny:
		return 2
	case core.ActionAllow:
		return 3
	default:
		return 0
	}
}

func idxToProdAction(idx int) core.PolicyAction {
	switch idx {
	case 1:
		return core.ActionAllowReadOnly
	case 2:
		return core.ActionDeny
	case 3:
		return core.ActionAllow
	default:
		return core.ActionConfirm
	}
}

// applyNetworkDrafts validates and saves the current modal drafts into the
// project's NetworkStore.
func (st *projectNetworkState) applyNetworkDrafts() error {
	if st == nil || st.netStore == nil {
		return nil
	}
	dialDur, err := parseOptionalDuration(st.dialTimeoutDraft, core.DefaultDialTimeout)
	if err != nil {
		return fmt.Errorf("dial timeout: %w", err)
	}
	tlsDur, err := parseOptionalDuration(st.tlsTimeoutDraft, core.DefaultTLSHandshakeTimeout)
	if err != nil {
		return fmt.Errorf("TLS handshake timeout: %w", err)
	}
	ttfbDur, err := parseOptionalDuration(st.ttfbTimeoutDraft, core.DefaultResponseHeaderTimeout)
	if err != nil {
		return fmt.Errorf("TTFB response header timeout: %w", err)
	}
	maxHops := core.DefaultMaxRedirects
	if strings.TrimSpace(st.maxRedirectsDraft) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(st.maxRedirectsDraft))
		if err != nil || n < 0 || n > 50 {
			return fmt.Errorf("max redirects must be an integer between 0 and 50")
		}
		maxHops = n
	}

	// Bind local certificate / private key paths if specified.
	type slotBind struct {
		slot string
		path string
	}
	for _, b := range []slotBind{
		{st.customCASlot, st.customCAPath},
		{st.clientCertSlot, st.clientCertPath},
		{st.clientKeySlot, st.clientKeyPath},
	} {
		if strings.TrimSpace(b.path) != "" {
			if err := st.netStore.BindCertSlot(st.scopeKey, b.slot, b.path); err != nil {
				return err
			}
		} else if strings.TrimSpace(b.slot) != "" {
			_ = st.netStore.BindCertSlot(st.scopeKey, b.slot, "")
		}
	}

	useSys := st.useSystemCA
	customCARef := ""
	if strings.TrimSpace(st.customCAPath) != "" && strings.TrimSpace(st.customCASlot) != "" {
		customCARef = core.FormatLocalFileRef(strings.TrimPrefix(strings.TrimSpace(st.customCASlot), core.LocalFileRefPrefix))
	}
	clientCertRef := ""
	if strings.TrimSpace(st.clientCertPath) != "" && strings.TrimSpace(st.clientCertSlot) != "" {
		clientCertRef = core.FormatLocalFileRef(strings.TrimPrefix(strings.TrimSpace(st.clientCertSlot), core.LocalFileRefPrefix))
	}
	clientKeyRef := ""
	if strings.TrimSpace(st.clientKeyPath) != "" && strings.TrimSpace(st.clientKeySlot) != "" {
		clientKeyRef = core.FormatLocalFileRef(strings.TrimPrefix(strings.TrimSpace(st.clientKeySlot), core.LocalFileRefPrefix))
	}

	cfg := platform.DeviceNetworkSettings{
		Timeouts: core.StageTimeouts{
			DialTimeout:           dialDur,
			TLSHandshakeTimeout:   tlsDur,
			ResponseHeaderTimeout: ttfbDur,
		},
		Redirect: core.RedirectPolicy{
			Mode:    idxToRedirectMode(st.redirectModeIdx),
			MaxHops: maxHops,
		},
		Proxy: core.ProxyConfig{
			Mode:           idxToProxyMode(st.proxyModeIdx),
			URL:            strings.TrimSpace(st.proxyURLDraft),
			NoProxy:        strings.TrimSpace(st.noProxyDraft),
			Username:       strings.TrimSpace(st.proxyUserDraft),
			Password:       st.proxyPassDraft,
			PasswordSecret: strings.TrimSpace(st.proxySecretDraft),
		},
		TLS: core.TLSConfig{
			UseSystemCA:   &useSys,
			CustomCARef:   customCARef,
			ClientCertRef: clientCertRef,
			ClientKeyRef:  clientKeyRef,
			ServerName:    strings.TrimSpace(st.sniServerNameDraft),
		},
		DevicePolicy: core.DeviceTargetPolicy{
			ProductionAction:        idxToProdAction(st.prodActionIdx),
			DeniedHosts:             splitCommaList(st.deniedHostsDraft),
			AllowedHosts:            splitCommaList(st.allowedHostsDraft),
			AllowInsecureTLS:        !st.enforceTLSVerify,
			AllowPlainHTTPWithCreds: !st.requireHTTPSCreds,
		},
		MaxBodyBytes: core.DefaultMaxBody,
	}
	return st.netStore.SaveDeviceSettings(cfg)
}

func parseOptionalDuration(raw string, def time.Duration) (time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return def, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	if d < 0 {
		return 0, fmt.Errorf("duration cannot be negative")
	}
	return d, nil
}

func splitCommaList(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		v := strings.TrimSpace(p)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// buildExecuteOptionsForTab constructs the full core.ExecuteOptions for a
// request Tab, combining the project's isolated CookieJar, device/project
// network settings, local CA/mTLS slot bindings, and B05 target policy.
func (a *App) buildExecuteOptionsForTab(
	ps *projectState,
	tab *Tab,
	req *core.Request,
	auth *core.AuthScheme,
	red *core.Redactor,
) core.ExecuteOptions {
	if ps == nil && tab != nil && tab.Owner != nil {
		ps = tab.Owner
	}
	if ps == nil && a != nil {
		ps = a.ps
	}
	st := projectNetStateFor(ps, a)
	ts := tabNetStateFor(tab)

	dev := st.netStore.DeviceSettings()
	pol := core.MergeTargetPolicy(&dev.DevicePolicy, nil)

	var envID, projectRoot string
	if ps != nil {
		envID = ps.currentEnv()
		if ps.project != nil {
			projectRoot = ps.project.Dir
			if auth == nil && req != nil {
				if eff, err := ps.project.ResolveEffectiveAuth(tab.Entry, req); err == nil && eff != nil {
					auth = eff.Scheme
				}
			}
		}
	}

	localFiles := st.netStore.LocalFileProviderFor(st.scopeKey, a.localFilesFor(ps))
	return core.ExecuteOptions{
		Timeouts:         dev.Timeouts,
		Redirect:         dev.Redirect,
		Proxy:            dev.Proxy,
		TLS:              dev.TLS,
		CookieJar:        st.cookieJar,
		DisableCookies:   !st.sendCookies,
		TargetPolicy:     pol,
		HasTargetPolicy:  true,
		EnvID:            envID,
		AuthScheme:       auth,
		Redactor:         red,
		Interactive:      true,
		Confirmed:        ts.policyConfirmed,
		ProjectRoot:      projectRoot,
		LocalFiles:       localFiles,
		Secrets:          a.mgrSecrets(),
		MaxResponseBytes: dev.MaxBodyBytes,
	}
}

// attachNetworkToPlan attaches the tab's ExecuteOptions onto plan.Network so
// core.Execute(ctx, plan, nil) honors all B04 transport, proxy, TLS/mTLS,
// redirect, CookieJar, and target policy settings.
func (a *App) attachNetworkToPlan(tab *Tab, req *core.Request, plan *core.Plan, red *core.Redactor) {
	if plan == nil {
		return
	}
	var ps *projectState
	if tab != nil && tab.Owner != nil {
		ps = tab.Owner
	} else if a != nil {
		ps = a.ps
	}
	opts := a.buildExecuteOptionsForTab(ps, tab, req, nil, red)
	opts.UnredactedResult = a != nil && a.historyPolicy().Unredacted
	plan.Network = &opts
}

// executeTabPlan executes plan with the tab's isolated CookieJar, network
// transport, and target policy options.
func (a *App) executeTabPlan(ctx context.Context, tab *Tab, req *core.Request, plan *core.Plan, red *core.Redactor) (*core.ExecResult, error) {
	a.attachNetworkToPlan(tab, req, plan, red)
	return core.Execute(ctx, plan, nil)
}

// openNetworkSettingsModal opens the Settings sheet at its Network & TLS
// category, which holds the transport, proxy, TLS and target-policy settings.
func (a *App) openNetworkSettingsModal(ps *projectState) {
	if ps == nil && a != nil {
		ps = a.ps
	}
	st := projectNetStateFor(ps, a)
	if st == nil {
		return
	}
	st.netErrMsg = ""
	// Drafts persist across openings, so recompute the inline FIX08 feedback
	// for whatever is currently in the fields instead of showing a stale
	// error (or hiding a still-invalid draft).
	st.timeoutErr = ""
	if err := validateStageTimeoutDrafts(st, a.networkMsg()); err != nil {
		st.timeoutErr = fmt.Sprintf(a.networkMsg().NetworkDraftsInvalidFmt, err)
	}
	a.settingsJump = int(settingsCategoryNetwork) + 1
	a.showSettings = true
}

// Network & TLS edits the active request timeout separately from device
// settings. Keep a field's label and input together, including proxy fields
// that used to lose their only description as soon as a value was entered.
func (a *App) networkSettingsPane(c *ui.Context, t *ui.Theme, tab *Tab) {
	ps := a.ps
	if tab != nil && tab.Owner != nil {
		ps = tab.Owner
	}
	st := projectNetStateFor(ps, a)
	if st == nil {
		return
	}
	nm, p := a.networkMsg(), uikit.PaletteFor(t)
	ui.Column(c).Gap(uikit.GapFields).FillWidth().Label("network-settings-pane").Children(func() {
		a.renderRequestTimeoutCard(c, t, tab, st, nm)
		settingsNote(c, p, nm.NetworkSaveHint)
		if st.netErrMsg != "" {
			settingsNote(c, p, st.netErrMsg).TextColor(t.Danger)
		}
		a.renderStageTimeoutCard(c, t, st, nm)
		settingsGroup(c, p, nm.RedirectHeader, func() {
			// Allow each policy to wrap independently. A single segmented
			// track cannot fit three complete policy descriptions.
			ui.RadioGroup(c, func() {
				for i, label := range []string{nm.RedirectFollowOpt, nm.RedirectNoneOpt, nm.RedirectSameOriginOpt} {
					if uikit.ActionCursor(ui.Radio(c, &st.redirectModeIdx, i, label).FillWidth().MinHeight(24)).Changed() {
						a.applyNetworkEdit(st, nm)
					}
				}
			}).FillWidth().Label(nm.RedirectModeLabel)
			if settingsInput(c, p, nm.MaxRedirectsLabel, &st.maxRedirectsDraft, strconv.Itoa(core.DefaultMaxRedirects)).Changed() {
				a.applyNetworkEdit(st, nm)
			}
			ui.Divider(c).Background(p.Hairline)
			settingsCheck(c, &st.sendCookies, nm.SendJarCookiesLabel, false)
			if settingsAction(c, p, nm.OpenCookieJarBtn, nil).Clicked() {
				a.openCookieJarModal(ps)
			}
		})
		settingsGroup(c, p, nm.ProxyHeader, func() {
			// Match idxToProxyMode; keep localized strings out of the store.
			if settingsMode(c, p, nm.ProxyModeLabel, &st.proxyModeIdx, []string{nm.ProxySystemOpt, nm.ProxyNoneOpt, "HTTP", "SOCKS5"}) {
				a.applyNetworkEdit(st, nm)
			}
			if st.proxyModeIdx != 2 && st.proxyModeIdx != 3 {
				return
			}
			proxyExample := "http://127.0.0.1:8080"
			if st.proxyModeIdx == 3 {
				proxyExample = "socks5://127.0.0.1:1080"
			}
			for _, field := range []struct {
				label string
				draft *string
				hint  string
			}{
				{nm.ProxyURLLabel, &st.proxyURLDraft, proxyExample},
				{nm.NoProxyLabel, &st.noProxyDraft, "localhost, .internal"},
				{nm.ProxyUserLabel, &st.proxyUserDraft, ""},
				{nm.ProxyPassLabel, &st.proxyPassDraft, ""},
				{nm.ProxySecretLabel, &st.proxySecretDraft, "proxy_pass"},
			} {
				input := settingsInput(c, p, field.label, field.draft, field.hint)
				if field.draft == &st.proxyPassDraft {
					input.Password()
				}
				if input.Changed() {
					a.applyNetworkEdit(st, nm)
				}
			}
		})
		settingsGroup(c, p, nm.TLSHeader, func() {
			settingsNote(c, p, nm.MTLSKeyLocalOnlyNote)
			if settingsCheck(c, &st.useSystemCA, nm.UseSystemCALabel, false).Changed() {
				a.applyNetworkEdit(st, nm)
			}
			if settingsInput(c, p, nm.SNIServerNameLabel, &st.sniServerNameDraft, "api.example.com").Changed() {
				a.applyNetworkEdit(st, nm)
			}
			for _, binding := range []struct {
				label, hint string
				slot, path  *string
			}{
				{nm.CustomCASlotLabel, "corp_ca", &st.customCASlot, &st.customCAPath},
				{nm.ClientCertSlotLabel, "client_cert", &st.clientCertSlot, &st.clientCertPath},
				{nm.ClientKeySlotLabel, "client_key", &st.clientKeySlot, &st.clientKeyPath},
			} {
				ui.Divider(c).Background(p.Hairline)
				settingsInput(c, p, binding.label, binding.slot, binding.hint)
				if settingsInput(c, p, nm.LocalPathLabel, binding.path, nm.LocalPathPlaceholder).Changed() {
					a.applyNetworkEdit(st, nm)
				}
			}
		})
		settingsGroup(c, p, nm.TargetPolicyHeader, func() {
			// Match idxToProdAction, including the distinction between
			// confirming changes and prohibiting them altogether.
			if settingsMode(c, p, nm.ProdActionLabel, &st.prodActionIdx, []string{nm.ProdConfirmOpt, nm.ProdReadOnlyOpt, nm.ProdDenyOpt, nm.ProdAllowOpt}) {
				a.applyNetworkEdit(st, nm)
			}
			if settingsInput(c, p, nm.DeniedHostsLabel, &st.deniedHostsDraft, "*.example.com").Changed() {
				a.applyNetworkEdit(st, nm)
			}
			if settingsInput(c, p, nm.AllowedHostsLabel, &st.allowedHostsDraft, "").Changed() {
				a.applyNetworkEdit(st, nm)
			}
			settingsNote(c, p, nm.HostListHint)
			if settingsCheck(c, &st.enforceTLSVerify, nm.EnforceTLSVerifyLabel, false).Changed() {
				a.applyNetworkEdit(st, nm)
			}
			if settingsCheck(c, &st.requireHTTPSCreds, nm.RequireHTTPSCredsLabel, false).Changed() {
				a.applyNetworkEdit(st, nm)
			}
		})
	})
}

// applyNetworkEdit applies the drafts after a field changes and keeps any
// error visible: stage-timeout errors next to their fields, others at the
// top of the pane. Invalid drafts never replace the last valid settings.
func (a *App) applyNetworkEdit(st *projectNetworkState, nm *networkMessages) {
	if st == nil {
		return
	}
	if err := st.applyNetworkDraftsFromUI(nm); err != nil {
		if st.timeoutErr == "" {
			st.netErrMsg = err.Error()
		} else {
			st.netErrMsg = ""
		}
		return
	}
	st.netErrMsg = ""
}

// responseNetworkView renders the Network & Redirects diagnostic tab inside the
// Response panel, showing wire transfer size vs decompressed body size,
// observed stage timings, TLS/mTLS metadata, and redirect hop audit records.
// The Network/TLS settings entry lives here, inside the view, instead of on a
// separate tool row, so the response tool row keeps a single line.
func (a *App) responseNetworkView(c *ui.Context, t *ui.Theme, tab *Tab, res *core.ExecResult, p uikit.Palette) {
	nm := a.networkMsg()
	if res == nil {
		return
	}
	ps := a.ps
	if tab != nil && tab.Owner != nil {
		ps = tab.Owner
	}

	ui.Column(c).Grow(1).FillWidth().Children(func() {
		// Settings entry for this view: the transport/proxy/TLS/target-policy
		// dialog used to sit on a second response tool row. It now belongs to
		// the Network view it configures.
		ui.Row(c).FillWidth().Gap(10).Padding(4, 12).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Hairline).Children(func() {
			ui.Text(c, nm.NetworkSection).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(p.Text)
			ui.Box(c).Grow(1)
			if uikit.ActionCursor(uikit.Button(c, nm.NetworkBtn)).Height(28).Padding(0, 10).FontSize(uikit.UIFontSize(c, 12)).Clicked() {
				a.openNetworkSettingsModal(ps)
			}
		})
		a.responseNetworkDetail(c, t, res, p)
	})
}

// responseNetworkDetail renders the scrollable diagnostic cards of the Network
// view. It is separate from the view header so the settings entry stays fixed
// while the diagnostic content scrolls.
func (a *App) responseNetworkDetail(c *ui.Context, t *ui.Theme, res *core.ExecResult, p uikit.Palette) {
	nm := a.networkMsg()
	tr := res.Trace
	if tr == nil {
		tr = &core.NetworkTrace{}
	}

	transferBytes := res.TransferSize
	if transferBytes <= 0 && res.BodySize > 0 {
		transferBytes = res.BodySize
	}
	encLabel := res.ContentEncoding
	if encLabel == "" {
		encLabel = "identity"
	}

	ui.Scroll(c).Grow(1).FillWidth().Padding(8, 12).Children(func() {
		ui.Column(c).Gap(10).FillWidth().Children(func() {
			// 1. Transfer Size vs Decompressed Body Size & Connection Summary
			ui.Column(c).Gap(4).Padding(8, 10).BorderWidth(1).BorderColor(p.Hairline).Radius(8).FillWidth().Children(func() {
				ui.Text(c, nm.TraceSummaryHeader).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600)
				traceKVRow(c, p, nm.TraceTransferSize, formatByteSize(transferBytes))
				traceKVRow(c, p, nm.TraceDecompressedSize, formatByteSize(res.BodySize))
				traceKVRow(c, p, nm.TraceEncoding, encLabel)
				if tr.RemoteAddr != "" {
					traceKVRow(c, p, nm.TraceRemoteAddr, tr.RemoteAddr)
				}
				reusedStr := nm.NoLabel
				if tr.ReusedConn {
					reusedStr = nm.YesLabel
				}
				traceKVRow(c, p, nm.TraceConnReused, reusedStr)
				if tr.ProxyUsed != "" {
					traceKVRow(c, p, nm.TraceProxyUsed, tr.ProxyUsed)
				}
			})

			// 2. Stage Timings (tnum, never faking 0ms for unobserved stages)
			ui.Column(c).Gap(4).Padding(8, 10).BorderWidth(1).BorderColor(p.Hairline).Radius(8).FillWidth().Children(func() {
				ui.Text(c, nm.StageTimeoutsHeader).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600)
				traceKVRow(c, p, nm.TraceStageDNS, formatObservedDuration(tr.DNSDuration, tr.DNSObserved, nm.TraceNotObserved))
				traceKVRow(c, p, nm.TraceStageConnect, formatObservedDuration(tr.ConnectDuration, tr.ConnectObserved, nm.TraceNotObserved))
				traceKVRow(c, p, nm.TraceStageTLS, formatObservedDuration(tr.TLSDuration, tr.TLSObserved, nm.TraceNotObserved))
				traceKVRow(c, p, nm.TraceStageWrite, formatObservedDuration(tr.WriteDuration, tr.WriteObserved, nm.TraceNotObserved))
				traceKVRow(c, p, nm.TraceStageTTFB, formatObservedDuration(tr.TTFBDuration, tr.TTFBObserved, nm.TraceNotObserved))
				traceKVRow(c, p, nm.TraceStageDownload, formatDuration(tr.DownloadDuration))
			})

			// 3. TLS & Certificate Details (if HTTPS or TLS metadata present)
			if tr.TLSVersion != "" || tr.CustomCAUsed || tr.ClientCertUsed || tr.TLSInsecureSkipVerify {
				ui.Column(c).Gap(4).Padding(8, 10).BorderWidth(1).BorderColor(p.Hairline).Radius(8).FillWidth().Children(func() {
					ui.Text(c, nm.TraceTLSHeader).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600)
					if tr.TLSInsecureSkipVerify {
						ui.Text(c, nm.TLSInsecureBadge).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(uikit.MethodColor("DELETE", p))
					}
					if tr.TLSVersion != "" {
						traceKVRow(c, p, "Protocol / Cipher", strings.TrimSpace(tr.TLSVersion+" · "+tr.TLSCipherSuite))
					}
					if tr.TLSServerName != "" {
						traceKVRow(c, p, "SNI ServerName", tr.TLSServerName)
					}
					if tr.CustomCAUsed {
						traceKVRow(c, p, "Custom CA", nm.YesLabel)
					}
					if tr.ClientCertUsed {
						traceKVRow(c, p, "mTLS Client Cert", nm.YesLabel)
					}
				})
			}

			// 4. Redirect Hop Chain
			ui.Column(c).Gap(4).Padding(8, 10).BorderWidth(1).BorderColor(p.Hairline).Radius(8).FillWidth().Children(func() {
				ui.Text(c, nm.TraceRedirectsHeader).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600)
				if len(res.Redirects) == 0 {
					ui.Text(c, nm.TraceNoRedirects).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
				} else {
					for i, hop := range res.Redirects {
						hop := hop
						ui.Row(c).Key(i).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
							ui.Text(c, fmt.Sprintf("#%d %d %s", hop.Hop, hop.StatusCode, hop.Method)).
								Width(90).FontSize(11).Font("monospace").FontFeatures("tnum").FontWeight(600).TextColor(p.Text)
							ui.Text(c, fmt.Sprintf("%s -> %s", hop.FromURL, hop.ToURL)).
								Grow(1).FontSize(11).Font("monospace").SingleLine().Selectable().TextColor(p.Muted)
							if hop.OriginChanged {
								ui.Text(c, nm.TraceCrossOriginBadge).FontSize(uikit.UIFontSize(c, 11)).TextColor(uikit.MethodColor("POST", p))
							}
							if hop.StrippedCredentials {
								ui.Text(c, nm.TraceStrippedBadge).FontSize(uikit.UIFontSize(c, 11)).FontWeight(600).TextColor(uikit.MethodColor("GET", p))
							}
						})
					}
				}
			})
		})
	})
}

func traceKVRow(c *ui.Context, p uikit.Palette, label, val string) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).FillWidth().Children(func() {
		ui.Text(c, label).Width(210).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).SingleLine()
		ui.Text(c, val).Grow(1).FontSize(12).Font("monospace").FontFeatures("tnum").Selectable().TextColor(p.Text).SingleLine()
	})
}

func formatObservedDuration(d time.Duration, observed bool, fallback string) string {
	if !observed {
		return fallback
	}
	return formatDuration(d)
}
