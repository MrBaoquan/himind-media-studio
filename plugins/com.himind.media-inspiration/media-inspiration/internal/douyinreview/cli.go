package douyinreview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type record = map[string]any
type cliRunner func(context.Context, ...string) (record, error)

const managedCLI = "HIMIND_ENV_DOUYIN_OPEN_CLI"

type reviewError struct {
	code, message string
}

func (e *reviewError) Error() string { return e.message }

func fail(code, message string) error { return &reviewError{code, message} }

func cliPath() (string, error) {
	if managed := os.Getenv(managedCLI); managed != "" {
		if filepath.IsAbs(managed) {
			if info, err := os.Stat(managed); err == nil && info.Mode().IsRegular() {
				return managed, nil
			}
		}
		return "", fail("CLI_MISSING", "Agent 托管的抖音开放 CLI 不可用")
	}
	if managedRuntimeAvailable() {
		return "", fail("CLI_MISSING", "请在 Agent 运行环境中安装抖音开放 CLI")
	}
	name := "douyin-open-cli"
	if runtime.GOOS == "windows" {
		name += ".exe"
		if base := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(base) {
			path := filepath.Join(base, "douyin-open-cli", "bin", name)
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				return path, nil
			}
		}
	}
	path, err := exec.LookPath(name)
	if err != nil || !filepath.IsAbs(path) {
		return "", fail("CLI_MISSING", "未找到抖音开放 CLI")
	}
	return path, nil
}

func managedRuntimeAvailable() bool {
	if os.Getenv(managedCLI) != "" {
		return true
	}
	report := os.Getenv("HIMIND_ENV_JSON")
	if report == "" {
		return false
	}
	var environment struct {
		Missing []struct {
			ID     string `json:"id"`
			Reason string `json:"reason"`
		} `json:"missing"`
	}
	// Older Agent builds publish the same report but only resolve built-in tool IDs.
	if json.Unmarshal([]byte(report), &environment) == nil {
		for _, missing := range environment.Missing {
			if missing.ID == "douyin-open-cli" && missing.Reason == "未知环境 id: douyin-open-cli" {
				return false
			}
		}
	}
	return true
}

// Keep stdout bounded without accepting a truncated JSON response as success.
type cliOutput struct {
	bytes.Buffer
	overflow bool
}

func (out *cliOutput) Write(p []byte) (int, error) {
	if out.Len()+len(p) > 4<<20 {
		out.overflow = true
		return len(p), nil
	}
	return out.Buffer.Write(p)
}

func runCLI(ctx context.Context, args ...string) (record, error) {
	path, err := cliPath()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	configureProcess(cmd)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(strings.ToUpper(entry), "=")
		if !strings.HasPrefix(key, "HIMIND_") && !strings.HasPrefix(key, "DOUYIN_OPEN_CLI_") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	var output cliOutput
	cmd.Stdout = &output
	cmd.Stderr = io.Discard
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, fail("CLI_TIMEOUT", "抖音请求超时，请稍后重试")
	}
	if output.overflow {
		return nil, fail("RESPONSE_TOO_LARGE", "抖音返回的数据过大")
	}
	decoder := json.NewDecoder(&output.Buffer)
	decoder.UseNumber()
	var value record
	if decoder.Decode(&value) != nil || value == nil {
		if err != nil {
			return nil, fail("CLI_FAILED", "抖音 CLI 未能完成请求")
		}
		return nil, fail("RESPONSE_FORMAT", "抖音返回了无法识别的数据，请检查 CLI 版本")
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return nil, fail("RESPONSE_FORMAT", "抖音返回了无法识别的数据，请检查 CLI 版本")
	}
	if ok, exists := value["ok"].(bool); !exists || !ok {
		return nil, cliFailure(value)
	}
	if err != nil {
		return nil, fail("CLI_FAILED", "抖音 CLI 未能完成请求")
	}
	return value, nil
}

func cliFailure(value record) error {
	code := textField(object(value["error"]), "code")
	switch code {
	case "AUTH_REQUIRED", "AUTH_EXPIRED", "TOKEN_EXPIRED", "CREDENTIALS_MISSING":
		return fail("AUTH_REQUIRED", "抖音登录已失效，请重新扫码")
	case "SCOPE_INSUFFICIENT", "AUTH_SCOPE_INSUFFICIENT", "PERMISSION_DENIED":
		return fail("SCOPE_INSUFFICIENT", "当前账号没有此项抖音数据权限")
	case "AUTH_REFRESH_FAILED":
		return fail(code, "暂时无法刷新抖音登录，请稍后重试")
	case "AUTH_DEVICE_UNAVAILABLE":
		return fail(code, "抖音暂时无法识别本机设备")
	case "QR_EXPIRED", "AUTH_QR_EXPIRED", "AUTH_PENDING_EXPIRED":
		return fail("QR_EXPIRED", "二维码已过期，请重新获取")
	case "AUTH_DENIED", "AUTH_QR_DENIED", "AUTH_PENDING_NOT_FOUND":
		return fail("AUTH_PENDING_ENDED", "本次扫码已结束，请重新获取二维码")
	case "REQUEST_TIMEOUT", "REQUEST_CANCELED":
		return fail("CLI_TIMEOUT", "抖音请求超时，请稍后重试")
	default:
		return fail("DOUYIN_REQUEST_FAILED", "抖音未能完成请求，请稍后重试")
	}
}

type connection struct {
	State          string `json:"state"`
	AccountKey     string `json:"account_key,omitempty"`
	ExpiresAt      string `json:"expires_at,omitempty"`
	ManagedRuntime bool   `json:"managed_runtime"`
}

func (s reviewService) status(ctx context.Context) (connection, error) {
	state := connection{State: "login_required", ManagedRuntime: managedRuntimeAvailable()}
	reply, err := s.cli(ctx, "auth", "status")
	if err != nil {
		var failure *reviewError
		if errors.As(err, &failure) {
			switch failure.code {
			case "CLI_MISSING":
				state.State = "cli_missing"
				return state, nil
			case "AUTH_REQUIRED":
				return state, nil
			}
		}
		return connection{}, err
	}
	data := businessData(reply)
	state.ExpiresAt = timeField(data, "expires_at")
	openID := textField(data, "open_id")
	if openID == "" {
		return state, nil
	}
	loggedIn, _ := data["logged_in"].(bool)
	expired, _ := data["token_expired"].(bool)
	switch textField(data, "credential_status") {
	case "token_expired":
		expired = true
	case "credentials_missing", "token_missing", "scope_metadata_missing":
		return state, nil
	}
	if loggedIn || expired {
		hash := sha256.Sum256([]byte(openID))
		state.AccountKey = hex.EncodeToString(hash[:])
		state.State = "connected"
		if expired {
			state.State = "expired"
		}
	}
	return state, nil
}

func (s reviewService) login(ctx context.Context, complete bool) (any, error) {
	flag := "--begin"
	if complete {
		flag = "--complete"
	}
	reply, err := s.cli(ctx, "auth", "login", flag)
	if err != nil {
		return nil, err
	}
	data := businessData(reply)
	switch textField(data, "status") {
	case "success":
		return s.status(ctx)
	case "pending":
		image := qrImage(textField(data, "qr_image_path"))
		if !complete && image == "" {
			return nil, fail("QR_UNAVAILABLE", "无法读取抖音二维码，请在官方 CLI 中完成扫码")
		}
		return record{
			"state": "pending", "qr": image, "expires_at": timeField(data, "expires_at"),
			"retry_after_seconds": numberField(data, "retry_after_seconds"),
		}, nil
	default:
		return nil, fail("AUTH_UNCONFIRMED", "抖音尚未确认登录结果")
	}
}

func qrImage(path string) string {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".png") {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	configDir, _ := os.UserConfigDir()
	allowed := false
	for _, base := range []string{os.TempDir(), filepath.Join(configDir, "douyin-open-cli"), filepath.Join(os.Getenv("LOCALAPPDATA"), "douyin-open-cli")} {
		if !filepath.IsAbs(base) {
			continue
		}
		root, rootErr := filepath.EvalSymlinks(base)
		if rootErr != nil {
			continue
		}
		rel, relErr := filepath.Rel(root, resolved)
		if relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			allowed = true
			break
		}
	}
	if !allowed {
		return ""
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 256<<10 {
		return ""
	}
	data, err := os.ReadFile(resolved)
	if err != nil || len(data) > 256<<10 || !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}
