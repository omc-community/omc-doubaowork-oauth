# OMC Doubao Work OAuth

[English](README.md) · [使用与配置说明](docs/USAGE.md)

专为 [Oh-My-CPA](https://github.com/WizisCool/oh-my-cpa) 适配、兼容 [CLIProxyAPI v8](https://github.com/router-for-me/CLIProxyAPI) 的原生 **Doubao Work（豆包工作）** 提供商插件。

本插件使用纯 Go 原生 HTTP 协议直接对接豆包服务端接口，**不依赖 ACP 协议，不需要安装 `doubao` CLI，也不依赖本地 Chrome / CDP**。

## 核心特性

- **原生扫码登录（`doubaowork`）**：
  - 自动完成设备注册（`device_register` + `ttwid/register`）与 `x-tt-passport-aid-sign` 签名获取 Passport 登录二维码。
  - 通过 CPA 内置插件资源路由（`/v0/resource/plugins/omc-doubaowork-oauth/qr`）提供独立扫码页，无需额外监听端口。
  - 在 5 分钟登录窗口内自动刷新 60 秒过期的二维码，并通过 `security_token_beat` 与 `account/info/v2` 保活校验会话。
- **实时工作模型发现**：
  - 优先调用 `/alice/slot/action_bar_v3/brief_list` 获取当前账号实时可用的 `office` 模型目录，并内置 `/chat` SSR 解析与基线模型目录作为兜底。
  - 支持多档推理强度（`low` / `medium` / `high` / `xhigh` / `max` / `auto`）与 `exclude_models` 过滤。
- **OpenAI 兼容请求执行（流式 & 非流式）**：
  - 支持标准 OpenAI Chat Completions 消息角色、思维链（`reasoning_content`）、函数工具调用（`tools` / `tool_choice` / `parallel_tool_calls` 及截断 JSON 抢救）和结构化输出（`response_format`）。
  - 超过 100 KB UTF-8 的超长提示词自动分级压缩，避免免费账号触发 `710010202` 参数拒绝。
  - 每次请求结束后自动删除临时会话（`batch_del_user_conv`），不污染豆包侧边栏对话历史。
  - 默认单凭证并发上限 `max_concurrency: 1`，遇到 `710022004` 风控验证时自动进入 5 分钟冷却，并每 30 秒通过只读 `/alice/user/launch` 探测提前恢复。
- **只读标准化配额展示**：
  - 只读汇总订阅额度、活动赠送额度、企业额度与活动卡余额，绝不触发任何网页端签到写操作。

## 快速配置

```yaml
plugins:
  enabled: true
  dir: /path/to/plugins
  configs:
    omc-doubaowork-oauth:
      enabled: true
      max_concurrency: 1
      client_version: "2.38.4"
      # 可选：当 CPA 位于反向代理或 OMC 后方时指定外部扫码页前缀
      # public_base_url: "https://omc.example.com/api/v1/plugin-host"
      # exclude_models:
      #   - doubao-auto
```

完整说明见 [docs/USAGE.md](docs/USAGE.md)。

## 本地构建与测试

```sh
make test
make vet
make build
```

## 许可证

[MIT](LICENSE)
