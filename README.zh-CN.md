<p align="center">
  <img src="assets/logo.png" width="96" height="96" alt="OMC Doubao Work OAuth logo">
</p>

<h1 align="center">OMC Doubao Work OAuth</h1>

<p align="center">
  <a href="https://github.com/WizisCool/oh-my-cpa">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/WizisCool/oh-my-cpa/main/apps/web/src/shared/assets/brand/omc-wordmark-dark.svg">
      <img src="https://raw.githubusercontent.com/WizisCool/oh-my-cpa/main/apps/web/src/shared/assets/brand/omc-wordmark-light.svg" alt="Oh-My-CPA" height="22">
    </picture>
  </a>
</p>

<p align="center">
  专为 Oh-My-CPA 适配，兼容
  <a href="https://github.com/router-for-me/CLIProxyAPI">CLIProxyAPI</a>
  的原生 Doubao Work（豆包工作）OAuth 登录
</p>

<p align="center">
  <a href="https://github.com/omc-community/omc-doubaowork-oauth/releases"><img src="https://img.shields.io/github/v/release/omc-community/omc-doubaowork-oauth?label=release" alt="Release"></a>
  <a href="https://github.com/omc-community/omc-doubaowork-oauth/actions/workflows/build.yml"><img src="https://github.com/omc-community/omc-doubaowork-oauth/actions/workflows/build.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/CLIProxyAPI-v8+-4f46e5" alt="CLIProxyAPI v8+">
  <img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license">
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a>
</p>

OMC Doubao Work OAuth 为 CLIProxyAPI 增加 `doubaowork` provider。在面板的 OAuth
流程中扫码登录豆包工作账号后，CPA 即可获得来自豆包工作目录的实时模型发现、兼容 OpenAI
的执行与工具调用以及标准化配额——无需 ACP 桥接、无需独立进程，也无需本地安装豆包 CLI
或浏览器自动化组件。

本项目是 [Oh-My-CPA](https://github.com/WizisCool/oh-my-cpa) 生态的一部分——
Oh-My-CPA 是 CLIProxyAPI 的自托管控制面板与用量观测台。

## 扫码登录，无需本地 CLI

Doubao Work 通过单个 OAuth 登录入口（`doubaowork`）完成登录，产出 `"type": "doubaowork"`
凭证。所有请求都在 CPA 进程内通过原生 HTTP 直接发出，使用持久化的 Passport Cookie 与桌面设备标识。

| 入口 | 登录标识 | 默认扫码外链 | API 主机 |
| --- | --- | --- | --- |
| Doubao Work | `doubaowork` | `https://omc-community.github.io/omc-doubaowork-oauth/qr/` | `https://www.doubao.com` |

在支持逐入口元数据的面板（CPA v8.0.51+）上，该入口以独立卡片呈现，带自己的名称和图标。
加载本插件需要 **CPA v8.0.49+**（schema 10 首次随该版本发布），独立的名称与图标需要
v8.0.51+。限流或风控挑战会在 **CPA v8.0.62+** 上冷却整个凭证；更旧的宿主只冷却上报的模型。

- 发起登录时自动完成桌面设备注册、获取 `ttwid`，并使用 `x-tt-passport-aid-sign` 签名请求
  Passport 登录二维码。
- 由于豆包桌面端 Passport 流程（`aid=1072024`）不提供官方网页外链授权页（`scan-login` 仅限
  移动端 App 内部打开），`auth.login.start` 默认直接返回本仓库托管于 GitHub Pages 的纯静态
  `https://` 外链页面，并将官方二维码 PNG 严格放在 URL 片段（`#exp=...&img=...`）中。根据
  RFC 3986，URL 片段永远不会随 HTTP 请求或 `Referer` 发往任何服务器，页面纯在浏览器本地渲染
  并立即清除地址栏片段。在 Oh-My-CPA、CPAMC、反向代理、自定义域名、内网/Tailscale IP、
  Docker 及跨设备复制链接场景下均零配置开箱即用，不硬编码 `127.0.0.1`，也不在侧边栏注册多余入口。
- 如运行在无法访问 GitHub Pages 的离线或纯内网环境，可配置 `public_base_url` 切换至 CPA 自托管
  的被动 `/qr` 页面，并在 5 分钟登录窗口内自动静默刷新 60 秒过期的二维码。

## 面板无关

所有面向用户的部分都由宿主渲染：OAuth 卡片、配置字段、静态资源和配额视图都通过 CPA 的插件
ABI 与管理 API 呈现。本插件不注册任何侧边栏菜单（所有资源均为 `menu: ""`），在
[Oh-My-CPA](https://github.com/WizisCool/oh-my-cpa) 中是一等公民，在 CPA 自带的
Management Center 或任何对接 CPA 管理 API 的面板中表现一致。

OAuth 发起和轮询使用 CPA 原生受认证管理 API。公共插件资源仅提供静态图标（`logo.png`、
`doubaowork.png`）、可选的 `omc.json` 描述声明，以及仅在显式配置 `public_base_url` 且存在
自托管活跃流程时才响应的被动只读视图（`/qr`、`/qr-image`、`/qr-status`）。这些路由绝不调用
宿主回调、不会在 `GET` 时发起登录流程，也不暴露任何 Cookie、令牌或设备标识。

## 功能

- 原生 Doubao Work 扫码 OAuth 登录，在 5 分钟登录窗口内自动刷新 60 秒过期的二维码。
- 通过 `security_token_beat` 与 `account/info/v2` 定期保活并校验 Passport 会话，同时完整保留
  宿主托管的凭证元数据。
- 通过 `/alice/slot/action_bar_v3/brief_list` 实时发现当前账号可用的 `office` 模型，内置
  `/chat` SSR 解析与 16 个基线模型兜底，支持推理强度档位（`low` 至 `max` / `auto`）与
  `exclude_models` 过滤。
- OpenAI 对话补全进出，支持流式与非流式，包含思维链（`block_type=10040` → `reasoning_content`）、
  工具调用（`tools`、`tool_choice`、`parallel_tool_calls`、纯文本快路径流式输出及截断 JSON 抢救）
  与结构化输出（`response_format`）。
- 超过 100 KB UTF-8 的提示词按三级自动压缩，避免免费账号触发 `710010202` 参数拒绝。
- 每轮对话结束后自动调用 `/im/conversation/batch_del_user_conv` 删除临时会话，不污染豆包侧边栏。
- 严格只读的标准化配额，汇总订阅额度、活动赠送额度、企业额度与活动卡余额，绝不调用网页签到写接口。
- 按凭证的并发控制（默认 `1`），遇 `710022004` 风控验证时自动进入 5 分钟冷却，并每 30 秒通过只读
  `/alice/user/launch` 探测提前恢复。
- 导入已有的 `"type": "doubaowork"` 凭证文件。

## 安装

使用 OMC 官方插件源：

```yaml
plugins:
  enabled: true
  dir: /path/to/plugins
  store-sources:
    - https://raw.githubusercontent.com/omc-community/omc-plugins/main/official.json
  configs:
    omc-doubaowork-oauth:
      enabled: true
```

然后在插件商店安装 `omc-doubaowork-oauth`，并在面板中打开它的 OAuth 卡片。商店与动态库名称为
`omc-doubaowork-oauth`；CPA 凭证 provider 标识保持为 `doubaowork`。登录、配置、配额与故障排查见
[docs/USAGE.md](docs/USAGE.md)。

推送 `v*` 标签时由 GitHub Actions 创建发布。

## 配置

| 字段 | 类型 | 默认值 | 可选值 |
| --- | --- | --- | --- |
| `max_concurrency` | 整数 | `1` | 每凭证 1–10 个并发对话请求（建议保持 `1` 以避免触发风控） |
| `client_version` | 字符串 | `2.38.4` | 向 Passport 与模型目录接口声明的豆包 CLI 版本号 |
| `public_base_url` | 字符串 | 空 | 可选自托管 `http(s)` 地址或根相对路径前缀（如 `https://cpa.internal`、`/api/v1/plugin-host`），用于离线/内网自托管 `/qr`；留空则使用默认外链扫码页 |
| `exclude_models` | 数组 | `[]` | 可选的模型 ID 或上游模型键列表，在模型发现阶段隐藏 |

## 开发

插件实现位于 [`go/`](go/)。模块下载完成后，测试无需网络：

```sh
cd go
go mod download
GOPROXY=off GOSUMDB=off go test ./...
GOPROXY=off GOSUMDB=off go vet ./...
```

为当前机器本地构建动态库：

```sh
cd go
CGO_ENABLED=1 go build -buildmode=c-shared -o ../build/omc-doubaowork-oauth.so .
```

macOS 使用 `.dylib`，Windows 使用 `.dll`。`build/` 已被 git 忽略。

CI 从标签构建以下发布产物：

```text
omc-doubaowork-oauth_<version>_linux_amd64.zip
omc-doubaowork-oauth_<version>_linux_arm64.zip
omc-doubaowork-oauth_<version>_darwin_amd64.zip
omc-doubaowork-oauth_<version>_darwin_arm64.zip
omc-doubaowork-oauth_<version>_windows_amd64.zip
omc-doubaowork-oauth_<version>_windows_arm64.zip
checksums.txt
omc-doubaowork-oauth.omc.json
```

每个压缩包根目录只包含命名正确的 `omc-doubaowork-oauth.so`、`omc-doubaowork-oauth.dylib` 或
`omc-doubaowork-oauth.dll`。`checksums.txt` 覆盖全部压缩包，插件商店下载后按它校验。
`omc-doubaowork-oauth.omc.json` 是 [docs/USAGE.md](docs/USAGE.md) 中描述的可选说明声明；
发布的字节与插件内嵌并对外提供的字节完全一致。

提交规范、测试要求与生态开发标准见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 项目结构

```text
.github/workflows/       CI 测试、原生构建与标签发布
.github/scripts/         发布打包、发布校验与原生 ABI 冒烟脚本
assets/logo.png          插件贴纸：插件在商店中的标识
assets/doubaowork.png    Doubao Work 登录入口图标
go/                      Go/cgo 插件实现与测试
go/assets/               内嵌图标与 omc.json 声明
pages/                   GitHub Pages 纯本地静态二维码登录页
docs/USAGE.md            运维安装与使用指南
```

Go 实现是独立代码。协议来源记录在 [NOTICE.md](NOTICE.md)。

## 许可证

[MIT](LICENSE)
