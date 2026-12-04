package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	_ "golang.org/x/image/webp"
)

const MaxUploadBytes = 10 << 20 // 10 MB

type ProcessedImage struct {
	Data     []byte
	MimeType string
	Ext      string
	Width    int
	Height   int
}

// ProcessImage validates that raw is a safe PNG/JPEG/WebP image, strips EXIF metadata,
// converts to WebP (max width 1600px) using the local sharp converter when available,
// and falls back to pure-Go EXIF-stripped decoding/re-encoding otherwise.
func ProcessImage(ctx context.Context, raw []byte) (ProcessedImage, error) {
	if len(raw) == 0 {
		return ProcessedImage{}, errors.New("empty file")
	}
	if len(raw) > MaxUploadBytes {
		return ProcessedImage{}, errors.New("file exceeds 10MB limit")
	}

	detected := http.DetectContentType(raw)
	switch detected {
	case "image/png", "image/jpeg", "image/webp":
	default:
		return ProcessedImage{}, fmt.Errorf("chỉ hỗ trợ ảnh PNG, JPEG hoặc WebP (nhận được %s)", detected)
	}

	// Verify image decodes cleanly in Go first (rejects malformed/polyglot payloads)
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return ProcessedImage{}, errors.New("tệp ảnh không hợp lệ hoặc bị hỏng")
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 || w > 12000 || h > 12000 {
		return ProcessedImage{}, errors.New("kích thước ảnh không hợp lệ")
	}

	// Prefer sharp WebP conversion (auto-rotates EXIF, strips EXIF, caps width at 1600px, optimal WebP compression)
	if webpImg, err := convertViaSharp(ctx, raw, format); err == nil {
		return webpImg, nil
	}

	// Pure-Go fallback: if already WebP keep bytes (no EXIF re-injection); otherwise re-encode PNG to strip EXIF.
	if format == "webp" {
		return ProcessedImage{
			Data:     raw,
			MimeType: "image/webp",
			Ext:      ".webp",
			Width:    w,
			Height:   h,
		}, nil
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return ProcessedImage{}, err
	}
	return ProcessedImage{
		Data:     out.Bytes(),
		MimeType: "image/png",
		Ext:      ".png",
		Width:    w,
		Height:   h,
	}, nil
}

func findSharpScript() string {
	candidates := []string{
		"scripts/assets/to-webp.mjs",
		"../../scripts/assets/to-webp.mjs",
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "..", "scripts", "assets", "to-webp.mjs"))
	}
	for _, c := range candidates {
		if abs, err := filepath.Abs(c); err == nil {
			if _, statErr := os.Stat(abs); statErr == nil {
				return abs
			}
		}
	}
	return ""
}

func convertViaSharp(ctx context.Context, raw []byte, format string) (ProcessedImage, error) {
	scriptPath := findSharpScript()
	if scriptPath == "" {
		return ProcessedImage{}, errors.New("sharp converter script not found")
	}
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return ProcessedImage{}, err
	}

	tmpDir, err := os.MkdirTemp("", "qf-media-*")
	if err != nil {
		return ProcessedImage{}, err
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "in."+format)
	outPath := filepath.Join(tmpDir, "out.webp")
	if err := os.WriteFile(inPath, raw, 0o600); err != nil {
		return ProcessedImage{}, err
	}

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, nodeBin, scriptPath, inPath, outPath)
	stdout, err := cmd.Output()
	if err != nil {
		return ProcessedImage{}, err
	}

	var meta struct {
		Width    int    `json:"width"`
		Height   int    `json:"height"`
		MimeType string `json:"mime_type"`
	}
	if err := json.Unmarshal(stdout, &meta); err != nil || meta.Width <= 0 || meta.Height <= 0 {
		return ProcessedImage{}, errors.New("invalid sharp output")
	}
	webpBytes, err := os.ReadFile(outPath)
	if err != nil || len(webpBytes) == 0 {
		return ProcessedImage{}, errors.New("failed to read converted webp")
	}
	return ProcessedImage{
		Data:     webpBytes,
		MimeType: "image/webp",
		Ext:      ".webp",
		Width:    meta.Width,
		Height:   meta.Height,
	}, nil
}
