package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const pluginStoreID = "omc-doubaowork-oauth"
const resourcePrefix = "/v0/resource/plugins/" + pluginStoreID

// publicAssetBaseURL is the published location of the same artwork the resource
// routes serve. OAuth entry logos use it because a panel reads a plugin logo as
// a document, and the store manifests are URLs too.
const publicAssetBaseURL = "https://raw.githubusercontent.com/omc-community/omc-doubaowork-oauth/refs/heads/main/assets/"

// pluginLogo is the plugin's own face in a store: the OMC page-curl sticker.
const pluginLogo = "logo.png"

// doubaoWorkMark is Doubao Work's own mark, carried by its sign-in card.
const doubaoWorkMark = "doubaowork.png"

//go:embed assets/logo.png
var pluginLogoPNG []byte

//go:embed assets/doubaowork.png
var doubaoWorkMarkPNG []byte

func resourceAssetURL(name string) string {
	switch name {
	case pluginLogo, doubaoWorkMark:
		return publicAssetBaseURL + name
	default:
		return ""
	}
}

// handleManagementResource serves deployed public assets and optional passive
// read-only QR sign-in views for self-hosted login flows (when public_base_url
// is explicitly configured). It never invokes a host callback, reads AuthDir,
// or exposes cookies, tokens, or device identifiers.
func handleManagementResource(req pluginapi.ManagementRequest) (pluginapi.ManagementResponse, error) {
	switch req.Path {
	case resourcePrefix + "/" + pluginLogo:
		if req.Method != http.MethodGet {
			return methodNotAllowed(), nil
		}
		return staticResponse("image/png", "public, max-age=86400", pluginLogoPNG), nil
	case resourcePrefix + "/" + doubaoWorkMark:
		if req.Method != http.MethodGet {
			return methodNotAllowed(), nil
		}
		return staticResponse("image/png", "public, max-age=86400", doubaoWorkMarkPNG), nil
	case omcResourcePath:
		if req.Method != http.MethodGet {
			return methodNotAllowed(), nil
		}
		return staticResponse("application/json; charset=utf-8", "no-cache", []byte(omcDescriptorJSON)), nil
	case resourcePrefix + "/qr":
		if req.Method != http.MethodGet {
			return methodNotAllowed(), nil
		}
		return serveQRPage(req), nil
	case resourcePrefix + "/qr-image":
		if req.Method != http.MethodGet {
			return methodNotAllowed(), nil
		}
		return serveQRImage(req), nil
	case resourcePrefix + "/qr-status":
		if req.Method != http.MethodGet {
			return methodNotAllowed(), nil
		}
		return serveQRStatus(req), nil
	default:
		return passiveNotFound(), nil
	}
}

func passiveNotFound() pluginapi.ManagementResponse {
	return pluginapi.ManagementResponse{
		StatusCode: http.StatusNotFound,
		Headers: http.Header{
			"Content-Type":           {"text/plain; charset=utf-8"},
			"Cache-Control":          {"no-store"},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: []byte("not found"),
	}
}

func methodNotAllowed() pluginapi.ManagementResponse {
	return pluginapi.ManagementResponse{
		StatusCode: http.StatusMethodNotAllowed,
		Headers: http.Header{
			"Allow":                  {http.MethodGet},
			"Content-Type":           {"text/plain; charset=utf-8"},
			"Cache-Control":          {"no-store"},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: []byte("method not allowed"),
	}
}

func staticResponse(contentType, cacheControl string, body []byte) pluginapi.ManagementResponse {
	return pluginapi.ManagementResponse{
		StatusCode: http.StatusOK,
		Headers: http.Header{
			"Content-Type":            {contentType},
			"Cache-Control":           {cacheControl},
			"X-Content-Type-Options":  {"nosniff"},
			"Content-Security-Policy": {"default-src 'none'; style-src 'unsafe-inline'"},
		},
		Body: append([]byte(nil), body...),
	}
}

func validFlowParam(req pluginapi.ManagementRequest) (string, bool) {
	flowID := strings.TrimSpace(req.Query.Get("flow"))
	if len(flowID) != 32 {
		return "", false
	}
	for i := 0; i < len(flowID); i++ {
		c := flowID[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return "", false
		}
	}
	return flowID, true
}

func serveQRImage(req pluginapi.ManagementRequest) pluginapi.ManagementResponse {
	flowID, ok := validFlowParam(req)
	if !ok {
		return passiveNotFound()
	}
	snap, found := snapshotFlow(flowID)
	if !found || len(snap.QRPNG) == 0 {
		return passiveNotFound()
	}
	return pluginapi.ManagementResponse{
		StatusCode: http.StatusOK,
		Headers: http.Header{
			"Content-Type":            {"image/png"},
			"Cache-Control":           {"no-store"},
			"X-Content-Type-Options":  {"nosniff"},
			"Content-Security-Policy": {"default-src 'none'"},
		},
		Body: snap.QRPNG,
	}
}

func serveQRStatus(req pluginapi.ManagementRequest) pluginapi.ManagementResponse {
	flowID, ok := validFlowParam(req)
	if !ok {
		return passiveNotFound()
	}
	snap, found := snapshotFlow(flowID)
	if !found {
		return passiveNotFound()
	}
	raw, _ := json.Marshal(map[string]any{
		"status":     snap.Status,
		"message":    snap.Message,
		"qr_version": snap.QRVersion,
		"expires_at": snap.FlowExpireAt,
	})
	return pluginapi.ManagementResponse{
		StatusCode: http.StatusOK,
		Headers: http.Header{
			"Content-Type":            {"application/json; charset=utf-8"},
			"Cache-Control":           {"no-store"},
			"X-Content-Type-Options":  {"nosniff"},
			"Content-Security-Policy": {"default-src 'none'"},
		},
		Body: raw,
	}
}

func serveQRPage(req pluginapi.ManagementRequest) pluginapi.ManagementResponse {
	flowID, ok := validFlowParam(req)
	if !ok {
		return passiveNotFound()
	}
	snap, found := snapshotFlow(flowID)
	if !found {
		return passiveNotFound()
	}
	doc := renderQRPageHTML(flowID, snap)
	return pluginapi.ManagementResponse{
		StatusCode: http.StatusOK,
		Headers: http.Header{
			"Content-Type":            {"text/html; charset=utf-8"},
			"Cache-Control":           {"no-store"},
			"X-Content-Type-Options":  {"nosniff"},
			"Content-Security-Policy": {"default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'"},
		},
		Body: []byte(doc),
	}
}

// renderQRPageHTML produces a self-contained QR login document for self-hosted
// deployments that explicitly configure public_base_url. Relative paths
// (./doubaowork.png, ./qr-image, ./qr-status) ensure the page works directly on
// CPA, through OMC's /api/v1/plugin-host proxy, and behind subpath proxies, and
// the script avoids location.pathname so OMC's HTML host shim passes cleanly.
func renderQRPageHTML(flowID string, snap flowSnapshot) string {
	escapedFlow := html.EscapeString(flowID)
	initialMsg := html.EscapeString(firstNonEmpty(snap.Message, "请使用豆包 App 扫码登录 / Scan with the Doubao app"))
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>Doubao Work 登录</title>
  <style>
    :root { color-scheme: light dark; --bg:#f5f7fb; --card:#ffffff; --text:#111827; --muted:#6b7280; --border:#e5e7eb; --accent:#2563eb; --ok:#16a34a; --err:#dc2626; }
    @media (prefers-color-scheme: dark) { :root { --bg:#0f172a; --card:#1e293b; --text:#f8fafc; --muted:#94a3b8; --border:#334155; --accent:#60a5fa; --ok:#4ade80; --err:#f87171; } }
    * { box-sizing: border-box; }
    body { margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 24px; background: var(--bg); color: var(--text); font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Microsoft YaHei", sans-serif; }
    .card { width: 100%%; max-width: 380px; background: var(--card); border: 1px solid var(--border); border-radius: 20px; padding: 28px 24px; text-align: center; box-shadow: 0 12px 32px rgba(15,23,42,.08); }
    .brand { display: flex; align-items: center; justify-content: center; gap: 10px; margin-bottom: 8px; }
    .brand img { width: 32px; height: 32px; display: block; }
    .brand h1 { font-size: 18px; margin: 0; font-weight: 600; }
    .sub { margin: 0 0 18px; color: var(--muted); font-size: 13px; line-height: 1.5; }
    .qr-box { width: 248px; height: 248px; margin: 0 auto 16px; padding: 12px; border-radius: 16px; background: #ffffff; border: 1px solid var(--border); display: flex; align-items: center; justify-content: center; }
    .qr-box img { width: 224px; height: 224px; display: block; border-radius: 8px; }
    .status { font-size: 14px; font-weight: 500; min-height: 22px; margin: 0 0 8px; color: var(--accent); }
    .status.ok { color: var(--ok); }
    .status.err { color: var(--err); }
    .hint { font-size: 12px; color: var(--muted); margin: 0; line-height: 1.5; }
  </style>
</head>
<body>
  <main class="card">
    <div class="brand">
      <img src="./doubaowork.png" alt="Doubao Work">
      <h1>豆包工作 · Doubao Work</h1>
    </div>
    <p class="sub">打开手机「豆包」App 扫一扫二维码确认登录</p>
    <div class="qr-box">
      <img id="qr" src="./qr-image?flow=%s&amp;v=%d" alt="Doubao Work Login QR Code">
    </div>
    <p id="status" class="status">%s</p>
    <p class="hint">二维码每分钟自动刷新；扫码确认后可关闭此窗口并返回控制台。</p>
  </main>
  <script>
    (function () {
      var flow = %q;
      var ver = %d;
      var qrEl = document.getElementById("qr");
      var stEl = document.getElementById("status");
      var stopped = false;
      function update(text, cls) {
        stEl.textContent = text;
        stEl.className = "status" + (cls ? " " + cls : "");
      }
      function tick() {
        if (stopped) return;
        fetch("./qr-status?flow=" + encodeURIComponent(flow), { cache: "no-store", credentials: "same-origin" })
          .then(function (r) {
            if (!r.ok) {
              stopped = true;
              update("登录会话已结束或已过期，请返回控制台重新发起。", "err");
              return null;
            }
            return r.json();
          })
          .then(function (d) {
            if (!d) return;
            if (typeof d.qr_version === "number" && d.qr_version !== ver) {
              ver = d.qr_version;
              qrEl.src = "./qr-image?flow=" + encodeURIComponent(flow) + "&v=" + ver;
            }
            if (d.status === "scanned") {
              update(d.message || "已扫码，请在手机豆包 App 中点击确认登录…", "");
            } else if (d.status === "success") {
              stopped = true;
              update("登录成功！请返回控制台。", "ok");
            } else if (d.status === "error") {
              stopped = true;
              update(d.message || "登录失败或已取消，请重新发起。", "err");
            } else {
              update(d.message || "等待扫码…", "");
            }
          })
          .catch(function () {});
        if (!stopped) setTimeout(tick, 1500);
      }
      setTimeout(tick, 1500);
    })();
  </script>
</body>
</html>`, escapedFlow, snap.QRVersion, initialMsg, flowID, snap.QRVersion)
}
