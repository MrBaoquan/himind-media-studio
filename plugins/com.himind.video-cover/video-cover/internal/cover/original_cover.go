package cover

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
)

const (
	originalCoverTemplateID  = "wanmei-final-html-v1"
	originalCoverPackID      = "wanmei-shiguang-cover-final"
	originalCoverPackVersion = "1.0.0"
	originalCoverPackSHA     = "f54feac554024bc0256c3106714ad620c00e3f5fe0d90e25f9d7a8e84c83bbfe"
	originalCoverHTMLSHA     = "29cdd45a63cfe00a5255b0affcd3493c2c7019bc473fccbc333d2a7990b263cd"
)

type originalCoverTemplate struct {
	root string
	html []byte
}

func readOriginalCoverResource(root, path, digest string, limit int64) ([]byte, error) {
	data, err := readPackFile(root, path, limit)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return nil, fmt.Errorf("中英联署原版的文件摘要不匹配：%s", path)
	}
	return data, nil
}

func loadOriginalCoverTemplate(root, source string) (templateSpec, error) {
	html, err := readOriginalCoverResource(root, "cover.html", originalCoverHTMLSHA, 1<<20)
	if err != nil {
		return templateSpec{}, err
	}
	return templateSpec{
		ID: originalCoverTemplateID, Name: "中英联署原版", Version: originalCoverPackVersion,
		PackID: originalCoverPackID, PackVersion: originalCoverPackVersion, PackContentSHA256: originalCoverPackSHA,
		StyleID: "editorial-gold-original", BrandID: "wanmei-shiguang", TemplateSHA256: originalCoverHTMLSHA,
		SignatureCN: "皖美拾光", SignatureEN: "LIGHT, GATHERED IN ANHUI", EngineVersion: EngineVersion,
		BaseWidth: BaseWidth, BaseHeight: BaseHeight, AspectRatio: "3:4", Source: source, FixedLayout: true,
		style:    editableOriginalStyle(),
		original: &originalCoverTemplate{root: root, html: html},
	}, nil
}

func editableOriginalStyle() Style {
	enabled := true
	return Style{
		Title:     TextStyle{X: .081, Y: .115, Width: .78, Size: .0625, MinSize: .049, LineHeight: 1.12, MaxLines: 2, Color: "#fcf9f1", Align: "left"},
		Detail:    TextStyle{X: .081, Width: .78, Size: .0394, MinSize: .031, LineHeight: 1.34, MaxLines: 2, Color: "#f1d58f", Align: "left"},
		Signature: TextStyle{X: .081, Y: .062, Width: .78, Size: .0215, LineHeight: 1.3, MaxLines: 1, Color: "#dfc17a", Align: "left"},
		FixedTypography: &Typography{
			Title:  &TextOverride{Bold: &enabled, Shadow: &enabled},
			Detail: &TextOverride{Font: "noto-serif", Bold: &enabled, Shadow: &enabled},
			Brand:  &TextOverride{Bold: &enabled, Shadow: &enabled},
		},
		DetailGap: .016, TextBottom: .92, VeilColor: "#050a0b", VeilStrength: .78, VeilCenter: .29, VeilSpread: .09,
		Frame: true, FrameWidth: 2.0 / 1080, FrameInset: .016, FrameColor: "#f5f0e9", FrameOpacity: .30,
		Grain: true, GrainStrength: .37, SealWidth: .11, SealRight: .053, SealBottom: .032, SealOpacity: .95,
	}
}

var originalCoverResources = []struct{ name, digest string }{
	{"fonts/NotoSerifSC-VF.ttf", "a4aed9985a5916fbf6690456f8732a9fccd517938e353165d4142b4f11a39280"},
	{"fonts/NotoSansSC-VF.ttf", "763146584cf0710223441356b4395e279021b0806c196614377a7a0174ae074a"},
	{"seal.png", "804cfa394dcc0b68b51136a236404b36cb6211366b2eae584c326aad12f83456"},
}

func (t originalCoverTemplate) editorAssets() (Assets, error) {
	var assets Assets
	for i, value := range []*[]byte{&assets.SerifFont, &assets.SansFont, &assets.SealPNG} {
		resource := originalCoverResources[i]
		data, err := readOriginalCoverResource(t.root, resource.name, resource.digest, 50<<20)
		if err != nil {
			return Assets{}, err
		}
		*value = data
	}
	return assets, nil
}

func validateOriginalCoverInput(in RenderInput) error {
	if in.Adjustments != (Adjustments{}) || in.Typography.custom() {
		return fmt.Errorf("中英联署原版使用固定版式和底图调色，可修改标题、副标题及画面焦点")
	}
	if in.FocusX != 0 && in.FocusX != .5 {
		return fmt.Errorf("中英联署原版的水平取景固定居中")
	}
	return nil
}

func originalCoverBrowser() string {
	for _, name := range []string{"chrome", "google-chrome", "chromium", "msedge"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
			root := os.Getenv(env)
			if root == "" {
				continue
			}
			for _, path := range []string{filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"), filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe")} {
				if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
					return path
				}
			}
		}
	} else if runtime.GOOS == "darwin" {
		const chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
		if info, err := os.Stat(chrome); err == nil && info.Mode().IsRegular() {
			return chrome
		}
	}
	return ""
}

func coverFileURL(path string) url.URL {
	path = filepath.ToSlash(path)
	if unc, ok := strings.CutPrefix(path, "//?/UNC/"); ok {
		path = "//" + unc
	} else {
		path = strings.TrimPrefix(path, "//?/")
	}
	if unc, ok := strings.CutPrefix(path, "//"); ok {
		host, rest, _ := strings.Cut(unc, "/")
		return url.URL{Scheme: "file", Host: host, Path: "/" + rest}
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return url.URL{Scheme: "file", Path: path}
}

// The extra row carries a readiness signal even if the browser has no console.
// The original template is width-limited, so its 3:4 canvas keeps the same scale.
const originalCoverReadyProbe = `<style>
#himind-cover-ready { position: fixed; left: 0; bottom: 0; width: 1px; height: 1px; background: #f500ed; z-index: 2147483647; }
</style><div id="himind-cover-ready"></div><script>
const readyProbe = document.querySelector("#himind-cover-ready");
const verifyCover = () => {
  if (document.body.dataset.ready !== "yes") return;
  const faces = [...document.fonts];
  if (!faces.some(face => face.family === "Wanmei Serif" && (face.status === "loaded" || !headline.textContent && !detail.textContent))) return;
  if (!faces.some(face => face.family === "Wanmei Sans" && face.status === "loaded")) return;
  readyProbe.style.backgroundColor = "#26d159";
};
new MutationObserver(verifyCover).observe(document.body, {attributes: true, attributeFilter: ["data-ready"]});
verifyCover();
</script>`

func originalCoverPixels(decoded image.Image, width, height int) (*image.RGBA, error) {
	if decoded.Bounds() != image.Rect(0, 0, width, height+1) {
		return nil, fmt.Errorf("原版封面截图尺寸与请求不一致：%s", decoded.Bounds())
	}
	state := color.NRGBAModel.Convert(decoded.At(0, height)).(color.NRGBA)
	switch state {
	case color.NRGBA{R: 245, G: 0, B: 237, A: 255}:
		return nil, fmt.Errorf("中英联署原版封面的字体或底图未就绪")
	case color.NRGBA{R: 38, G: 209, B: 89, A: 255}:
		canvas := image.NewRGBA(image.Rect(0, 0, width, height))
		xdraw.Copy(canvas, image.Point{}, decoded, canvas.Bounds(), xdraw.Src, nil)
		return canvas, nil
	default:
		return nil, fmt.Errorf("浏览器未显示中英联署原版封面")
	}
}

func (t originalCoverTemplate) render(src image.Image, width, height int, in RenderInput) (*image.RGBA, error) {
	browser := originalCoverBrowser()
	if browser == "" {
		return nil, fmt.Errorf("未找到 Chromium 浏览器，无法生成中英联署原版封面")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	stage, err := os.MkdirTemp("", "himind-cover-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	if err := os.Mkdir(filepath.Join(stage, "fonts"), 0o700); err != nil {
		return nil, err
	}
	for _, asset := range originalCoverResources {
		data, err := readOriginalCoverResource(t.root, asset.name, asset.digest, 50<<20)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(stage, asset.name), data, 0o600); err != nil {
			return nil, err
		}
	}
	// Only the pinned template is executed. Its staged copy may load the accompanying local assets.
	const policy = `<head><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src file: data:; font-src file:; style-src 'unsafe-inline'; script-src 'unsafe-inline'">`
	page := bytes.Replace(t.html, []byte("<head>"), []byte(policy), 1)
	page = bytes.Replace(page, []byte("photo.naturalWidth && headline.textContent ?"), []byte("photo.naturalWidth ?"), 1)
	page = bytes.Replace(page, []byte("</body>"), []byte(originalCoverReadyProbe+"</body>"), 1)
	pagePath := filepath.Join(stage, "cover.html")
	if err := os.WriteFile(pagePath, page, 0o600); err != nil {
		return nil, err
	}
	framePath := filepath.Join(stage, "frame.png")
	frameBytes, err := encodeImage(src, "png")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(framePath, frameBytes, 0o600); err != nil {
		return nil, err
	}
	frameURL := coverFileURL(framePath)
	pageURL := coverFileURL(pagePath)
	pageURL.RawQuery = url.Values{
		"image": {frameURL.String()}, "title": {in.Title}, "detail": {in.Detail},
		"focus": {strconv.FormatFloat(clamp01(in.FocusY)*100, 'f', -1, 64)},
	}.Encode()
	screenshot := filepath.Join(stage, "cover.png")
	cmd := exec.CommandContext(ctx, browser, "--headless=new", "--no-first-run", "--disable-extensions",
		"--disable-background-networking", "--disable-background-timer-throttling", "--hide-scrollbars",
		"--allow-file-access-from-files",
		"--force-color-profile=srgb", "--force-device-scale-factor=1",
		"--user-data-dir="+filepath.Join(stage, "profile"), "--window-size="+fmt.Sprintf("%d,%d", width, height+1),
		"--virtual-time-budget=6000", "--screenshot="+screenshot, pageURL.String())
	cmd.Dir = stage
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("中英联署原版封面渲染失败：%w", err)
	}
	file, err := os.Open(screenshot)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	decoded, err := png.Decode(file)
	if err != nil {
		return nil, err
	}
	return originalCoverPixels(decoded, width, height)
}
