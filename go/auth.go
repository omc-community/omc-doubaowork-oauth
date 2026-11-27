package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const (
	// externalQRViewerURL is the zero-config, pure client-side static QR page
	// published from this repository on GitHub Pages. The QR PNG is passed in
	// the URL fragment (#exp=...&img=...), which browsers never transmit over
	// HTTP or in Referer headers, so it works behind any reverse proxy, domain,
	// LAN/Tailscale IP, OMC console, or cross-device copy-paste.
	externalQRViewerURL = "https://omc-community.github.io/omc-doubaowork-oauth/qr/"

	// signInTimeout is the overall self-hosted QR sign-in window (when
	// public_base_url is explicitly configured). Individual Doubao QR tokens
	// expire every ~60s and refresh transparently during polling.
	signInTimeout = 5 * time.Minute

	// externalSignInTimeout bounds default external-viewer flows: 60s to scan
	// plus up to 60s confirmation grace after scanning in the Doubao app.
	externalSignInTimeout = 2 * time.Minute

	// qrRefreshMargin triggers a silent QR refresh before Passport expires the
	// current 60s token so the user always sees a scannable code.
	qrRefreshMargin = 5 * time.Second

	// flowDoneGrace keeps a completed flow's status readable briefly so the /qr
	// page can display the success/error banner before disappearing. Secrets are
	// scrubbed from the flow immediately on completion.
	flowDoneGrace = 20 * time.Second

	// refreshInterval controls how often CPA validates and keeps the Passport
	// cookie session alive via security_token_beat + account/info/v2.
	refreshInterval = 12 * time.Hour

	// refreshLead schedules refresh before the earliest session cookie expiry.
	refreshLead = 24 * time.Hour

	passportGetQRPath       = "/passport/web/get_qrcode/"
	passportCheckQRPath     = "/passport/web/check_qrconnect/"
	passportAccountInfoPath = "/passport/account/info/v2/"
	passportTokenBeatPath   = "/passport/doubao/security_token_beat/"
	deviceRegisterPath      = "/service/2/desktop/device_register/"
	ttwidRegisterPath       = "/ttwid/register/"
	userLaunchPath          = "/alice/user/launch"
)

// expiredError marks a sign-in Doubao refused or can no longer renew: the host
// must ask the user to sign in again instead of retrying refresh forever.
type expiredError struct{ message string }

func (e *expiredError) Error() string { return e.message }

func signInExpired() error {
	return &expiredError{message: "Doubao Work sign-in has expired; sign in again"}
}

// nowFunc is overridden in tests to verify deterministic aidSign & expiry behavior.
var nowFunc = time.Now

// aidSign computes ByteDance Passport's x-tt-passport-aid-sign header and UTC
// noon timestamp for the given aid, path, and appKey.
//
// Derivation (verified against Doubao CLI v2.38.4 and accounts.doubao.com):
//
//	ts  = unix(UTC noon of current date)
//	prk = HMAC-SHA256(key = utf8(ts), msg = utf8(appKey))
//	okm = HMAC-SHA256(key = prk, msg = 0x01)
//	sig = hex(HMAC-SHA256(key = okm, msg = utf8("aid=<aid>&path=<path>&ts=<ts>")))
func aidSign(aid, path, appKey string, now time.Time) (string, string) {
	u := now.UTC()
	noon := time.Date(u.Year(), u.Month(), u.Day(), 12, 0, 0, 0, time.UTC)
	ts := strconv.FormatInt(noon.Unix(), 10)

	h1 := hmac.New(sha256.New, []byte(ts))
	h1.Write([]byte(appKey))
	prk := h1.Sum(nil)

	h2 := hmac.New(sha256.New, prk)
	h2.Write([]byte{0x01})
	okm := h2.Sum(nil)

	h3 := hmac.New(sha256.New, okm)
	h3.Write([]byte("aid=" + aid + "&path=" + path + "&ts=" + ts))
	return ts, hex.EncodeToString(h3.Sum(nil))
}

type qrLoginFlow struct {
	mu           sync.Mutex
	id           string
	selfHosted   bool
	deviceID     string
	installID    string
	qrToken      string
	qrPNG        []byte
	qrExpireAt   int64
	qrVersion    int
	flowExpireAt int64
	status       string
	message      string
	cookies      []cookieRecord
	doneAt       time.Time
}

type flowSnapshot struct {
	Status       string
	Message      string
	QRPNG        []byte
	QRVersion    int
	FlowExpireAt int64
}

var (
	flowsMu     sync.Mutex
	activeFlows = map[string]*qrLoginFlow{}
)

func pruneExpiredFlowsLocked(now time.Time) {
	nowUnix := now.Unix()
	for id, f := range activeFlows {
		f.mu.Lock()
		expired := nowUnix >= f.flowExpireAt || (!f.doneAt.IsZero() && now.Sub(f.doneAt) > flowDoneGrace)
		f.mu.Unlock()
		if expired {
			delete(activeFlows, id)
		}
	}
}

func putFlow(f *qrLoginFlow) {
	flowsMu.Lock()
	defer flowsMu.Unlock()
	pruneExpiredFlowsLocked(nowFunc())
	activeFlows[f.id] = f
}

func getFlow(id string) (*qrLoginFlow, bool) {
	flowsMu.Lock()
	defer flowsMu.Unlock()
	pruneExpiredFlowsLocked(nowFunc())
	f, ok := activeFlows[id]
	return f, ok
}

func snapshotFlow(id string) (flowSnapshot, bool) {
	f, ok := getFlow(id)
	if !ok {
		return flowSnapshot{}, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.selfHosted {
		return flowSnapshot{}, false
	}
	if nowFunc().Unix() >= f.flowExpireAt && f.doneAt.IsZero() {
		return flowSnapshot{}, false
	}
	var pngCopy []byte
	if len(f.qrPNG) > 0 {
		pngCopy = append([]byte(nil), f.qrPNG...)
	}
	return flowSnapshot{
		Status:       f.status,
		Message:      f.message,
		QRPNG:        pngCopy,
		QRVersion:    f.qrVersion,
		FlowExpireAt: f.flowExpireAt,
	}, true
}

func closeAllFlows() {
	flowsMu.Lock()
	defer flowsMu.Unlock()
	for id, f := range activeFlows {
		f.mu.Lock()
		f.cookies = nil
		f.qrToken = ""
		f.qrPNG = nil
		f.mu.Unlock()
		delete(activeFlows, id)
	}
}

// qrLoginURL builds the user-facing QR sign-in URL.
//
// By default (when public_base_url is unset), it returns an external HTTPS link
// to this repository's static GitHub Pages viewer with the official ByteDance
// QR PNG encoded strictly in the URL fragment (#exp=...&img=...). Per RFC 3986,
// URL fragments are never sent over HTTP or in Referer headers, so the link
// works out of the box across Oh-My-CPA, CPAMC, reverse proxies, custom
// domains, LAN/Tailscale IPs, Docker, and cross-device copy-paste without
// hardcoding 127.0.0.1 or registering a sidebar menu.
//
// When public_base_url is explicitly configured (or passed per request in
// metadata["public_base_url"]), it switches to the self-hosted passive /qr
// route on CPA with 5-minute automatic QR refresh for offline/intranet setups.
func qrLoginURL(metadata map[string]any, flowID string, qr qrCodeResult) (string, bool) {
	if pub := getConfig().PublicBaseURL; pub != "" {
		return joinQRPageURL(pub, flowID), true
	}
	if metaBase := metadataPublicBaseURL(metadata); metaBase != "" {
		return joinQRPageURL(metaBase, flowID), true
	}
	encoded := base64.RawURLEncoding.EncodeToString(qr.PNG)
	return fmt.Sprintf("%s#exp=%d&img=%s", externalQRViewerURL, qr.ExpireAt, encoded), false
}

func joinQRPageURL(base, flowID string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return resourcePrefix + "/qr?flow=" + flowID
	}
	if strings.HasSuffix(base, resourcePrefix) {
		base = strings.TrimRight(strings.TrimSuffix(base, resourcePrefix), "/")
	}
	return base + resourcePrefix + "/qr?flow=" + flowID
}

func metadataPublicBaseURL(metadata map[string]any) string {
	if len(metadata) == 0 {
		return ""
	}
	raw, ok := metadata["public_base_url"].(string)
	if !ok {
		return ""
	}
	cleaned, ok := normalizePublicBaseURL(raw)
	if !ok {
		return ""
	}
	return cleaned
}

func validateLoginProvider(provider string) error {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "", credentialProvider, pluginStoreID:
		return nil
	default:
		return errors.New("unknown login entry: use doubaowork")
	}
}

// startLogin registers a desktop device, acquires ttwid, requests a Passport QR
// code, and returns the external fragment QR link (or self-hosted /qr URL when
// public_base_url is explicitly configured).
func startLogin(req pluginapi.AuthLoginStartRequest, sender httpSender) (pluginapi.AuthLoginStartResponse, error) {
	var out pluginapi.AuthLoginStartResponse
	if req.Host.AuthDir == "" {
		return out, errors.New("CPA auth directory unavailable")
	}
	if err := validateLoginProvider(req.Provider); err != nil {
		return out, err
	}
	key, err := loadStateKey(req.Host.AuthDir)
	if err != nil {
		return out, err
	}
	flowBytes, err := newNonce()
	if err != nil {
		return out, errors.New("cannot generate login flow")
	}
	flowID := hex.EncodeToString(flowBytes)

	now := nowFunc()
	deviceID, installID, cookies, err := registerDevice(sender, now)
	if err != nil {
		return out, err
	}
	if nextCookies, err := registerTTWid(sender, cookies, now); err == nil {
		cookies = nextCookies
	}
	qr, cookies, err := fetchQRCode(sender, deviceID, installID, cookies, now)
	if err != nil {
		return out, err
	}

	loginURL, selfHosted := qrLoginURL(req.Metadata, flowID, qr)
	timeout := externalSignInTimeout
	var flowPNG []byte
	if selfHosted {
		timeout = signInTimeout
		flowPNG = qr.PNG
	}

	expires := now.Add(timeout)
	state, err := sealState(key, loginState{Expires: expires.Unix(), Flow: flowBytes})
	if err != nil {
		return out, err
	}
	flow := &qrLoginFlow{
		id:           flowID,
		selfHosted:   selfHosted,
		deviceID:     deviceID,
		installID:    installID,
		qrToken:      qr.Token,
		qrPNG:        flowPNG,
		qrExpireAt:   qr.ExpireAt,
		qrVersion:    1,
		flowExpireAt: expires.Unix(),
		status:       "pending",
		message:      "等待手机豆包 App 扫码登录…",
		cookies:      cookies,
	}
	putFlow(flow)

	return pluginapi.AuthLoginStartResponse{
		Provider:  credentialProvider,
		URL:       loginURL,
		State:     state,
		ExpiresAt: expires.UTC(),
	}, nil
}

// pollLogin checks Passport QR scan status, silently refreshes expired 60s QR
// tokens for self-hosted flows, and builds the persisted credential once the
// user confirms sign-in on their phone.
func pollLogin(req pluginapi.AuthLoginPollRequest, sender httpSender) (pluginapi.AuthLoginPollResponse, error) {
	pending := pluginapi.AuthLoginPollResponse{Status: pluginapi.AuthLoginStatusPending}
	key, err := loadStateKey(req.Host.AuthDir)
	if err != nil {
		return pending, err
	}
	s, err := openState(key, req.State)
	if err != nil {
		return pending, err
	}
	flowID := hex.EncodeToString(s.Flow)
	now := nowFunc()
	if now.Unix() >= s.Expires {
		markFlowTerminal(flowID, "error", "登录已超时，请重新发起扫码登录。")
		return pluginapi.AuthLoginPollResponse{
			Status:  pluginapi.AuthLoginStatusError,
			Message: "Doubao Work sign-in expired; sign in again",
		}, nil
	}
	flow, ok := getFlow(flowID)
	if !ok {
		return pluginapi.AuthLoginPollResponse{
			Status:  pluginapi.AuthLoginStatusError,
			Message: "Doubao Work sign-in flow expired; sign in again",
		}, nil
	}

	flow.mu.Lock()
	defer flow.mu.Unlock()

	if now.Unix() >= flow.flowExpireAt {
		flow.finishLocked("error", "登录已超时，请重新发起扫码登录。", now)
		return pluginapi.AuthLoginPollResponse{
			Status:  pluginapi.AuthLoginStatusError,
			Message: "Doubao Work sign-in expired; sign in again",
		}, nil
	}
	if !flow.doneAt.IsZero() {
		return pluginapi.AuthLoginPollResponse{
			Status:  pluginapi.AuthLoginStatusError,
			Message: "Doubao Work sign-in flow has already finished",
		}, nil
	}

	// Self-hosted flows refresh the QR proactively before its ~60s Passport token lapses.
	// External static-viewer flows keep polling the original QR token so the code on screen matches.
	if flow.selfHosted && (flow.qrToken == "" || (flow.qrExpireAt > 0 && now.Unix() >= flow.qrExpireAt-int64(qrRefreshMargin.Seconds()))) {
		if err := refreshFlowQRLocked(sender, flow, now); err != nil {
			return pending, nil
		}
		return pluginapi.AuthLoginPollResponse{
			Status:  pluginapi.AuthLoginStatusPending,
			Message: "QR code refreshed; scan with Doubao app",
		}, nil
	}

	res, nextCookies, err := checkQRConnect(sender, flow.deviceID, flow.installID, flow.qrToken, flow.cookies, now)
	if len(nextCookies) > 0 {
		flow.cookies = nextCookies
	}
	if err != nil {
		// Transient upstream hiccup: stay pending so the next host poll retries.
		return pending, nil
	}

	switch strings.ToLower(strings.TrimSpace(res.Status)) {
	case "", "new", "waiting":
		if !flow.selfHosted && flow.status != "scanned" && flow.qrExpireAt > 0 && now.Unix() >= flow.qrExpireAt+5 {
			flow.finishLocked("error", "二维码已过期，请返回控制台点击重试生成新二维码。", now)
			return pluginapi.AuthLoginPollResponse{
				Status:  pluginapi.AuthLoginStatusError,
				Message: "Doubao Work QR code expired; click Retry to generate a new QR code",
			}, nil
		}
		flow.status = "pending"
		flow.message = "等待手机豆包 App 扫码登录…"
		return pending, nil
	case "scanned":
		flow.status = "scanned"
		flow.message = "已扫码，请在手机豆包 App 中确认登录…"
		return pluginapi.AuthLoginPollResponse{
			Status:  pluginapi.AuthLoginStatusPending,
			Message: "QR code scanned; confirm sign-in in the Doubao app",
		}, nil
	case "expired":
		if !flow.selfHosted {
			flow.finishLocked("error", "二维码已过期，请返回控制台点击重试生成新二维码。", now)
			return pluginapi.AuthLoginPollResponse{
				Status:  pluginapi.AuthLoginStatusError,
				Message: "Doubao Work QR code expired; click Retry to generate a new QR code",
			}, nil
		}
		if err := refreshFlowQRLocked(sender, flow, now); err != nil {
			flow.finishLocked("error", "二维码刷新失败，请重新发起登录。", now)
			return pluginapi.AuthLoginPollResponse{
				Status:  pluginapi.AuthLoginStatusError,
				Message: "Doubao Work QR code refresh failed; sign in again",
			}, nil
		}
		return pluginapi.AuthLoginPollResponse{
			Status:  pluginapi.AuthLoginStatusPending,
			Message: "QR code refreshed; scan with Doubao app",
		}, nil
	case "refused", "canceled", "cancelled":
		flow.finishLocked("error", "已在手机端取消或拒绝登录。", now)
		return pluginapi.AuthLoginPollResponse{
			Status:  pluginapi.AuthLoginStatusError,
			Message: "Doubao Work sign-in was declined",
		}, nil
	case "confirmed":
		cred, err := finalizeQRLogin(sender, flow, res.RedirectURL, now)
		if err != nil {
			flow.finishLocked("error", "登录校验失败："+err.Error(), now)
			return pluginapi.AuthLoginPollResponse{
				Status:  pluginapi.AuthLoginStatusError,
				Message: err.Error(),
			}, nil
		}
		flow.finishLocked("success", "登录成功！", now)
		return pluginapi.AuthLoginPollResponse{
			Status: pluginapi.AuthLoginStatusSuccess,
			Auth:   authFor(cred),
		}, nil
	default:
		return pending, nil
	}
}

func (f *qrLoginFlow) finishLocked(status, message string, now time.Time) {
	f.status = status
	f.message = message
	f.doneAt = now
	f.cookies = nil
	f.qrToken = ""
	f.qrPNG = nil
}

func markFlowTerminal(flowID, status, message string) {
	if f, ok := getFlow(flowID); ok {
		f.mu.Lock()
		if f.doneAt.IsZero() {
			f.finishLocked(status, message, nowFunc())
		}
		f.mu.Unlock()
	}
}

func refreshFlowQRLocked(sender httpSender, flow *qrLoginFlow, now time.Time) error {
	qr, cookies, err := fetchQRCode(sender, flow.deviceID, flow.installID, flow.cookies, now)
	if err != nil {
		return err
	}
	flow.cookies = cookies
	flow.qrToken = qr.Token
	flow.qrPNG = qr.PNG
	flow.qrExpireAt = qr.ExpireAt
	flow.qrVersion++
	flow.status = "pending"
	flow.message = "二维码已自动刷新，请使用豆包 App 扫码…"
	return nil
}

func finalizeQRLogin(sender httpSender, flow *qrLoginFlow, redirectURL string, now time.Time) (credential, error) {
	cookies := flow.cookies
	// Follow Passport redirect on doubao.com if session cookies weren't already
	// set directly on check_qrconnect.
	if findCookie(cookies, "sessionid", "sessionid_ss", "sid_tt") == "" && isSafeDoubaoURL(redirectURL) {
		if resp, err := sender.Do(pluginapi.HTTPRequest{
			Method: "GET",
			URL:    redirectURL,
			Headers: http.Header{
				"User-Agent": {cliUserAgent()},
				"Cookie":     {cookieHeaderFor(cookies, redirectURL, now)},
			},
		}); err == nil {
			cookies = mergeCookies(cookies, parseSetCookieHeaders(resp.Headers, redirectURL, now), now)
		}
	}
	if findCookie(cookies, "sessionid", "sessionid_ss", "sid_tt") == "" {
		return credential{}, errors.New("Doubao Work sign-in returned no session cookies")
	}
	acct, cookies, err := fetchAccountInfo(sender, flow.deviceID, flow.installID, cookies, now)
	if err != nil {
		return credential{}, err
	}
	c := credential{
		Type:           credentialProvider,
		UID:            acct.UID,
		Name:           acct.Name,
		BotID:          defaultBotID,
		Country:        "CN",
		DeviceID:       flow.deviceID,
		InstallID:      flow.installID,
		WebID:          flow.deviceID,
		TTWid:          findCookie(cookies, "ttwid"),
		Cookies:        cookies,
		SessionExpires: earliestSessionExpiry(cookies),
		UpdatedAt:      now.Unix(),
	}
	if launch, nextCookies, err := fetchLaunchInfo(sender, c, now); err == nil {
		c.Cookies = nextCookies
		c.BotID = firstNonEmpty(launch.BotID, c.BotID)
		c.Country = firstNonEmpty(launch.Country, c.Country)
		c.WebID = firstNonEmpty(launch.WebID, c.WebID)
		c.TTWid = firstNonEmpty(findCookie(c.Cookies, "ttwid"), c.TTWid)
		if exp := earliestSessionExpiry(c.Cookies); exp > 0 {
			c.SessionExpires = exp
		}
	}
	return c, nil
}

func isSafeDoubaoURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "doubao.com" || strings.HasSuffix(host, ".doubao.com")
}

// registerDevice calls ByteDance's desktop device_register endpoint to obtain a
// real device_id and install_id pair bound to this login session.
func registerDevice(sender httpSender, now time.Time) (string, string, []cookieRecord, error) {
	ver := getConfig().ClientVersion
	endpoint := fmt.Sprintf("%s%s?aid=%s&device_platform=desktop&version_code=%s",
		deviceRegisterHost, deviceRegisterPath, cliAID, url.QueryEscape(ver))
	payload, _ := json.Marshal(map[string]any{
		"magic_tag": "ss_app_log",
		"header": map[string]any{
			"aid":             1072024,
			"app_name":        "doubao-cli",
			"app_version":     ver,
			"app_language":    "zh",
			"channel":         "production",
			"region":          "CN",
			"os":              "Linux",
			"os_version":      "6.0",
			"device_model":    "x86_64",
			"device_platform": "desktop",
			"pc_uuid":         newUUID(),
			"tz_name":         "Asia/Shanghai",
		},
		"_gen_time": now.UnixMilli(),
	})
	resp, err := sender.Do(pluginapi.HTTPRequest{
		Method: "POST",
		URL:    endpoint,
		Headers: http.Header{
			"Content-Type": {"application/json"},
			"User-Agent":   {cliUserAgent()},
		},
		Body: payload,
	})
	if err != nil {
		return "", "", nil, errors.New("Doubao device registration transport failed")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", nil, fmt.Errorf("Doubao device registration failed: HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		DeviceIDStr  string      `json:"device_id_str"`
		DeviceID     json.Number `json:"device_id"`
		InstallIDStr string      `json:"install_id_str"`
		InstallID    json.Number `json:"install_id"`
	}
	if json.Unmarshal(resp.Body, &parsed) != nil {
		return "", "", nil, errors.New("Doubao device registration returned invalid JSON")
	}
	deviceID := firstNonEmpty(parsed.DeviceIDStr, parsed.DeviceID.String())
	installID := firstNonEmpty(parsed.InstallIDStr, parsed.InstallID.String())
	if deviceID == "" || deviceID == "0" {
		return "", "", nil, errors.New("Doubao device registration returned no device_id")
	}
	cookies := parseSetCookieHeaders(resp.Headers, endpoint, now)
	return deviceID, installID, cookies, nil
}

func registerTTWid(sender httpSender, cookies []cookieRecord, now time.Time) ([]cookieRecord, error) {
	endpoint := webHost + ttwidRegisterPath
	payload, _ := json.Marshal(map[string]any{
		"aid":              497858,
		"service":          "www.doubao.com",
		"union":            true,
		"unionHost":        "",
		"needFid":          false,
		"fid":              "",
		"migrate_priority": 0,
	})
	resp, err := sender.Do(pluginapi.HTTPRequest{
		Method: "POST",
		URL:    endpoint,
		Headers: http.Header{
			"Content-Type": {"application/json"},
			"User-Agent":   {webUserAgent},
			"Origin":       {webHost},
			"Referer":      {webHost + "/"},
		},
		Body: payload,
	})
	if err != nil {
		return cookies, err
	}
	return mergeCookies(cookies, parseSetCookieHeaders(resp.Headers, endpoint, now), now), nil
}

type qrCodeResult struct {
	PNG      []byte
	Token    string
	ExpireAt int64
}

func passportBaseQuery(deviceID, installID, ts string) url.Values {
	return url.Values{
		"aid":                    {cliAID},
		"ts":                     {ts},
		"next":                   {webHost},
		"did":                    {deviceID},
		"device_id":              {deviceID},
		"iid":                    {installID},
		"version_code":           {getConfig().ClientVersion},
		"passport_jssdk_version": {"5.4.1"},
		"passport_jssdk_type":    {"lite"},
		"is_from_ttaccountsdk":   {"1"},
		"language":               {"zh"},
		"account_app_language":   {"zh-CN"},
		"device_platform":        {"desktop"},
		"os_type":                {"2"},
	}
}

func fetchQRCode(sender httpSender, deviceID, installID string, cookies []cookieRecord, now time.Time) (qrCodeResult, []cookieRecord, error) {
	ts, sig := aidSign(cliAID, passportGetQRPath, cliAppKey, now)
	endpoint := accountsHost + passportGetQRPath + "?" + passportBaseQuery(deviceID, installID, ts).Encode()
	headers := http.Header{}
	headers.Set("Accept", "application/json, text/javascript")
	headers.Set("X-Tt-Passport-Aid-Sign", sig)
	headers.Set("User-Agent", cliUserAgent())
	if cookie := cookieHeaderFor(cookies, endpoint, now); cookie != "" {
		headers.Set("Cookie", cookie)
	}
	resp, err := sender.Do(pluginapi.HTTPRequest{Method: "GET", URL: endpoint, Headers: headers})
	if err != nil {
		return qrCodeResult{}, cookies, errors.New("Doubao QR code request failed")
	}
	cookies = mergeCookies(cookies, parseSetCookieHeaders(resp.Headers, endpoint, now), now)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return qrCodeResult{}, cookies, fmt.Errorf("Doubao QR code request failed: HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Message string `json:"message"`
		Data    struct {
			QRCode      string `json:"qrcode"`
			Token       string `json:"token"`
			ExpireTime  int64  `json:"expire_time"`
			ErrorCode   int    `json:"error_code"`
			Description string `json:"description"`
		} `json:"data"`
	}
	if json.Unmarshal(resp.Body, &parsed) != nil {
		return qrCodeResult{}, cookies, errors.New("Doubao QR code response was invalid JSON")
	}
	if parsed.Data.Token == "" || parsed.Data.QRCode == "" {
		msg := firstNonEmpty(parsed.Data.Description, parsed.Message, "missing QR code")
		return qrCodeResult{}, cookies, fmt.Errorf("Doubao QR code unavailable: %s", msg)
	}
	rawQR := strings.TrimSpace(parsed.Data.QRCode)
	if idx := strings.Index(rawQR, ","); strings.HasPrefix(rawQR, "data:") && idx >= 0 {
		rawQR = rawQR[idx+1:]
	}
	pngBytes, err := base64.StdEncoding.DecodeString(rawQR)
	if err != nil || len(pngBytes) == 0 {
		return qrCodeResult{}, cookies, errors.New("Doubao returned an unreadable QR code image")
	}
	exp := parsed.Data.ExpireTime
	if exp <= 0 {
		exp = now.Unix() + 60
	}
	return qrCodeResult{PNG: pngBytes, Token: parsed.Data.Token, ExpireAt: exp}, cookies, nil
}

type qrCheckResult struct {
	Status      string
	RedirectURL string
	ErrorCode   int
	Description string
}

func checkQRConnect(sender httpSender, deviceID, installID, token string, cookies []cookieRecord, now time.Time) (qrCheckResult, []cookieRecord, error) {
	ts, sig := aidSign(cliAID, passportCheckQRPath, cliAppKey, now)
	q := passportBaseQuery(deviceID, installID, ts)
	q.Set("token", token)
	endpoint := accountsHost + passportCheckQRPath + "?" + q.Encode()
	headers := http.Header{}
	headers.Set("Accept", "application/json, text/javascript")
	headers.Set("X-Tt-Passport-Aid-Sign", sig)
	headers.Set("User-Agent", cliUserAgent())
	if csrf := findCookie(cookies, "passport_csrf_token", "passport_csrf_token_default"); csrf != "" {
		headers.Set("x-tt-passport-csrf-token", csrf)
	}
	if cookie := cookieHeaderFor(cookies, endpoint, now); cookie != "" {
		headers.Set("Cookie", cookie)
	}
	resp, err := sender.Do(pluginapi.HTTPRequest{Method: "GET", URL: endpoint, Headers: headers})
	if err != nil {
		return qrCheckResult{}, cookies, err
	}
	cookies = mergeCookies(cookies, parseSetCookieHeaders(resp.Headers, endpoint, now), now)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return qrCheckResult{}, cookies, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Data struct {
			Status      string `json:"status"`
			RedirectURL string `json:"redirect_url"`
			ErrorCode   int    `json:"error_code"`
			Description string `json:"description"`
		} `json:"data"`
	}
	if json.Unmarshal(resp.Body, &parsed) != nil {
		return qrCheckResult{}, cookies, errors.New("invalid QR poll response")
	}
	return qrCheckResult{
		Status:      parsed.Data.Status,
		RedirectURL: parsed.Data.RedirectURL,
		ErrorCode:   parsed.Data.ErrorCode,
		Description: parsed.Data.Description,
	}, cookies, nil
}

type accountInfo struct {
	UID  string
	Name string
}

func fetchAccountInfo(sender httpSender, deviceID, installID string, cookies []cookieRecord, now time.Time) (accountInfo, []cookieRecord, error) {
	q := url.Values{
		"aid":                {cliAID},
		"device_platform":    {"desktop"},
		"account_sdk_source": {"web"},
		"sdk_version":        {"2.2.11-doubao.0"},
		"device_id":          {deviceID},
		"iid":                {installID},
		"version_code":       {getConfig().ClientVersion},
	}
	endpoint := accountsHost + passportAccountInfoPath + "?" + q.Encode()
	headers := http.Header{
		"Accept":     {"application/json"},
		"User-Agent": {cliUserAgent()},
	}
	if cookie := cookieHeaderFor(cookies, endpoint, now); cookie != "" {
		headers.Set("Cookie", cookie)
	}
	resp, err := sender.Do(pluginapi.HTTPRequest{Method: "GET", URL: endpoint, Headers: headers})
	if err != nil {
		return accountInfo{}, cookies, errors.New("Doubao account check transport failed")
	}
	cookies = mergeCookies(cookies, parseSetCookieHeaders(resp.Headers, endpoint, now), now)
	if resp.StatusCode == http.StatusUnauthorized {
		return accountInfo{}, cookies, signInExpired()
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return accountInfo{}, cookies, fmt.Errorf("Doubao account check failed: HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Message string `json:"message"`
		Data    struct {
			UserIDStr        string      `json:"user_id_str"`
			UserID           json.Number `json:"user_id"`
			ScreenName       string      `json:"screen_name"`
			Name             string      `json:"name"`
			IsVisitorAccount bool        `json:"is_visitor_account"`
			ErrorCode        int         `json:"error_code"`
			Description      string      `json:"description"`
		} `json:"data"`
	}
	if json.Unmarshal(resp.Body, &parsed) != nil {
		return accountInfo{}, cookies, errors.New("Doubao account check returned invalid JSON")
	}
	if parsed.Data.ErrorCode == 710012000 || parsed.Data.ErrorCode == 710012001 || parsed.Data.ErrorCode == 8 || parsed.Data.ErrorCode == 1009 {
		return accountInfo{}, cookies, signInExpired()
	}
	if strings.EqualFold(parsed.Message, "error") && parsed.Data.ErrorCode != 0 {
		return accountInfo{}, cookies, signInExpired()
	}
	if parsed.Data.IsVisitorAccount {
		return accountInfo{}, cookies, signInExpired()
	}
	uid := firstNonEmpty(parsed.Data.UserIDStr, parsed.Data.UserID.String())
	if uid == "" || uid == "0" {
		return accountInfo{}, cookies, signInExpired()
	}
	return accountInfo{
		UID:  uid,
		Name: firstNonEmpty(parsed.Data.ScreenName, parsed.Data.Name, uid),
	}, cookies, nil
}

func sendSecurityTokenBeat(sender httpSender, c credential, now time.Time) ([]cookieRecord, error) {
	q := url.Values{
		"aid":                {cliAID},
		"device_id":          {c.DeviceID},
		"iid":                {c.InstallID},
		"version_code":       {getConfig().ClientVersion},
		"device_platform":    {"desktop"},
		"account_sdk_source": {"web"},
		"sdk_version":        {"2.2.11-doubao.0"},
		"os_type":            {"2"},
		"terminal_type":      {"1"},
	}
	endpoint := accountsHost + passportTokenBeatPath + "?" + q.Encode()
	headers := http.Header{
		"Accept":       {"application/json, text/javascript"},
		"Content-Type": {"application/json"},
		"User-Agent":   {cliUserAgent()},
	}
	if csrf := c.csrfToken(); csrf != "" {
		headers.Set("x-tt-passport-csrf-token", csrf)
	}
	if cookie := cookieHeaderFor(c.Cookies, endpoint, now); cookie != "" {
		headers.Set("Cookie", cookie)
	}
	resp, err := sender.Do(pluginapi.HTTPRequest{
		Method:  "POST",
		URL:     endpoint,
		Headers: headers,
		Body:    []byte("{}"),
	})
	if err != nil {
		return c.Cookies, err
	}
	return mergeCookies(c.Cookies, parseSetCookieHeaders(resp.Headers, endpoint, now), now), nil
}

type launchInfo struct {
	BotID   string
	Country string
	WebID   string
}

func fetchLaunchInfo(sender httpSender, c credential, now time.Time) (launchInfo, []cookieRecord, error) {
	endpoint := webHost + userLaunchPath + "?" + c.webQueryParams().Encode()
	headers := c.webHeaders(endpoint, map[string]string{"Content-Type": "application/json"}, now)
	resp, err := sender.Do(pluginapi.HTTPRequest{
		Method:  "POST",
		URL:     endpoint,
		Headers: headers,
		Body:    []byte("{}"),
	})
	if err != nil {
		return launchInfo{}, c.Cookies, err
	}
	cookies := mergeCookies(c.Cookies, parseSetCookieHeaders(resp.Headers, endpoint, now), now)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return launchInfo{}, cookies, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Code int `json:"code"`
		Data struct {
			AssistantBotID string `json:"assistant_bot_id"`
			Country        string `json:"country"`
			Config         struct {
				WebID string `json:"web_id"`
			} `json:"config"`
		} `json:"data"`
	}
	if json.Unmarshal(resp.Body, &parsed) != nil {
		return launchInfo{}, cookies, errors.New("invalid launch response")
	}
	if parsed.Code == 710012000 || parsed.Code == 710012001 {
		return launchInfo{}, cookies, signInExpired()
	}
	return launchInfo{
		BotID:   strings.TrimSpace(parsed.Data.AssistantBotID),
		Country: strings.TrimSpace(parsed.Data.Country),
		WebID:   strings.TrimSpace(parsed.Data.Config.WebID),
	}, cookies, nil
}

// authFor maps a credential to the auth record CPA persists.
func authFor(c credential) pluginapi.AuthData {
	raw, _ := json.Marshal(c)
	sum := sha256.Sum256([]byte(credentialProvider + "\x00" + c.UID))
	id := "doubaowork-" + hex.EncodeToString(sum[:12]) + ".json"
	label := c.label()
	return pluginapi.AuthData{
		Provider:         credentialProvider,
		ID:               id,
		FileName:         id,
		Label:            label,
		StorageJSON:      raw,
		Metadata:         map[string]any{"email": label, "type": credentialProvider, "oauth_provider": credentialProvider},
		NextRefreshAfter: nextRefresh(c),
	}
}

func nextRefresh(c credential) time.Time {
	now := nowFunc().UTC()
	next := now.Add(refreshInterval)
	if exp := c.sessionExpiry(); !exp.IsZero() {
		if beforeExp := exp.Add(-refreshLead); beforeExp.Before(next) {
			next = beforeExp
		}
	}
	if next.Before(now.Add(time.Minute)) {
		return now.Add(time.Minute)
	}
	return next
}

type refreshFlight struct {
	done   chan struct{}
	result credential
	err    error
}

var (
	refreshMu      sync.Mutex
	refreshFlights = map[string]*refreshFlight{}
)

// refreshCredential validates the Passport session, pings security_token_beat,
// absorbs refreshed Set-Cookie headers, and preserves host-managed metadata.
func refreshCredential(req pluginapi.AuthRefreshRequest, sender httpSender) (pluginapi.AuthRefreshResponse, error) {
	var out pluginapi.AuthRefreshResponse
	c, err := readCredential(req.StorageJSON)
	if err != nil {
		return out, errors.New("invalid Doubao Work credential")
	}
	key := req.AuthID
	if key == "" {
		key = c.UID
	}
	refreshMu.Lock()
	if flight := refreshFlights[key]; flight != nil {
		refreshMu.Unlock()
		<-flight.done
		if flight.err != nil {
			return out, flight.err
		}
		return buildRefreshResponse(req, flight.result), nil
	}
	flight := &refreshFlight{done: make(chan struct{})}
	refreshFlights[key] = flight
	refreshMu.Unlock()

	flight.result, flight.err = renewOnce(sender, c)
	refreshMu.Lock()
	delete(refreshFlights, key)
	refreshMu.Unlock()
	close(flight.done)
	if flight.err != nil {
		return out, flight.err
	}
	return buildRefreshResponse(req, flight.result), nil
}

func buildRefreshResponse(req pluginapi.AuthRefreshRequest, refreshed credential) pluginapi.AuthRefreshResponse {
	raw, _ := json.Marshal(refreshed)
	metadata := refreshMetadata(req, refreshed)
	metadata["email"] = refreshed.label()
	metadata["type"] = credentialProvider
	metadata["oauth_provider"] = credentialProvider
	next := nextRefresh(refreshed)
	return pluginapi.AuthRefreshResponse{
		Auth: pluginapi.AuthData{
			Provider:         credentialProvider,
			ID:               req.AuthID,
			Label:            refreshed.label(),
			StorageJSON:      raw,
			Metadata:         metadata,
			NextRefreshAfter: next,
		},
		NextRefreshAfter: next,
	}
}

func renewOnce(sender httpSender, c credential) (credential, error) {
	now := nowFunc()
	if updatedCookies, err := sendSecurityTokenBeat(sender, c, now); err == nil {
		c.Cookies = updatedCookies
	}
	acct, updatedCookies, err := fetchAccountInfo(sender, c.DeviceID, c.InstallID, c.Cookies, now)
	if err != nil {
		return credential{}, err
	}
	c.Type = credentialProvider
	c.Cookies = updatedCookies
	c.UID = firstNonEmpty(acct.UID, c.UID)
	c.Name = firstNonEmpty(acct.Name, c.Name)
	if c.BotID == "" || c.Country == "" {
		if launch, launchCookies, err := fetchLaunchInfo(sender, c, now); err == nil {
			c.Cookies = launchCookies
			c.BotID = firstNonEmpty(launch.BotID, c.BotID, defaultBotID)
			c.Country = firstNonEmpty(launch.Country, c.Country, "CN")
			c.WebID = firstNonEmpty(launch.WebID, c.WebID, c.DeviceID)
		}
	}
	c.TTWid = firstNonEmpty(findCookie(c.Cookies, "ttwid"), c.TTWid)
	if exp := earliestSessionExpiry(c.Cookies); exp > 0 {
		c.SessionExpires = exp
	}
	c.UpdatedAt = now.Unix()
	return c, nil
}

// parseAuth recognizes an existing "type": "doubaowork" auth file and
// republishes it while preserving all host-managed metadata.
func parseAuth(req pluginapi.AuthParseRequest) pluginapi.AuthParseResponse {
	switch strings.ToLower(strings.TrimSpace(req.Provider)) {
	case "", credentialProvider, pluginStoreID:
	default:
		return pluginapi.AuthParseResponse{}
	}
	var persisted struct {
		Type  string `json:"type"`
		Email string `json:"email"`
	}
	if json.Unmarshal(req.RawJSON, &persisted) != nil {
		return pluginapi.AuthParseResponse{}
	}
	if persisted.Type != "" && !strings.EqualFold(strings.TrimSpace(persisted.Type), credentialProvider) {
		return pluginapi.AuthParseResponse{}
	}
	c, err := readCredential(req.RawJSON)
	if err != nil {
		return pluginapi.AuthParseResponse{}
	}
	name := req.FileName
	if name == "" {
		name = req.Path
	}
	label := strings.TrimSpace(persisted.Email)
	if label == "" {
		label = c.label()
	}
	metadata := persistedMetadata(req.RawJSON, c)
	metadata["email"] = label
	metadata["type"] = credentialProvider
	metadata["oauth_provider"] = credentialProvider
	return pluginapi.AuthParseResponse{
		Handled: true,
		Auth: pluginapi.AuthData{
			Provider:         credentialProvider,
			ID:               name,
			FileName:         req.FileName,
			Label:            label,
			StorageJSON:      append([]byte(nil), req.RawJSON...),
			Metadata:         metadata,
			NextRefreshAfter: nextRefresh(c),
		},
	}
}

// persistedMetadata returns host-managed metadata next to the credential while
// stripping the credential's own JSON keys so refreshed fields cannot be
// overwritten by stale parse-time copies.
func persistedMetadata(raw []byte, own any) map[string]any {
	var metadata map[string]any
	if json.Unmarshal(raw, &metadata) != nil || metadata == nil {
		return make(map[string]any)
	}
	for _, key := range credentialJSONKeys(own) {
		delete(metadata, key)
	}
	return metadata
}

func refreshMetadata(req pluginapi.AuthRefreshRequest, own any) map[string]any {
	metadata := persistedMetadata(req.StorageJSON, own)
	for key, value := range req.Metadata {
		metadata[key] = value
	}
	for _, key := range credentialJSONKeys(own) {
		delete(metadata, key)
	}
	return metadata
}

func credentialJSONKeys(own any) []string {
	t := reflect.TypeOf(own)
	if t == nil {
		return nil
	}
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	keys := make([]string, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name != "" {
			keys = append(keys, name)
		}
	}
	return keys
}
