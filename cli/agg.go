package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// aggVersion is the pinned release of https://github.com/asciinema/agg
// that is downloaded when agg is not already installed.
const aggVersion = "v1.9.0"

type aggAsset struct {
	name   string
	sha256 string
}

var aggAssets = map[string]aggAsset{
	"linux/amd64":   {"agg-x86_64-unknown-linux-gnu", "f111e315cd71056b116302342553dd765b7297579ed511f111d0cedb442aeda6"},
	"linux/arm64":   {"agg-aarch64-unknown-linux-gnu", "2b4be407b97e00e1c313a41d154ced8fa3d02c560c8f47a0db4950a2576444c9"},
	"linux/arm":     {"agg-arm-unknown-linux-gnueabihf", "b542e392f32df9749b3503c449cfd4a568dbd46f63777f7322ab14795cbf986c"},
	"darwin/amd64":  {"agg-x86_64-apple-darwin", "1462150b611d231d2950d10a676303eaeb1019ff330735882aaae09b52e2e1c1"},
	"darwin/arm64":  {"agg-aarch64-apple-darwin", "742b2b6230529b72f310acb835e9479496000f2eabc97b0993cabe1d7fe70171"},
	"windows/amd64": {"agg-x86_64-pc-windows-msvc.exe", "810baf5506e74ca65d8ed85be3db58791086c8b7b0a17c9018d7fede473f0055"},
}

// EnsureAgg returns the path to an agg executable. It prefers one found in
// PATH, then a cached copy, and otherwise downloads the pinned release into
// the user cache directory after verifying its checksum.
func EnsureAgg(status io.Writer) (string, error) {
	if p, err := exec.LookPath("agg"); err == nil {
		return p, nil
	}

	asset, ok := aggAssets[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", fmt.Errorf("no agg build available for %s/%s; install agg manually", runtime.GOOS, runtime.GOARCH)
	}

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cacheDir, "autotyper")
	target := filepath.Join(dir, "agg-"+aggVersion)
	if runtime.GOOS == "windows" {
		target += ".exe"
	}
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}

	fmt.Fprintf(status, "Preparing GIF renderer (agg %s)...\n", aggVersion)
	url := fmt.Sprintf("https://github.com/asciinema/agg/releases/download/%s/%s", aggVersion, asset.name)
	if err := downloadVerified(url, asset.sha256, dir, target); err != nil {
		return "", fmt.Errorf("could not download agg: %w (install it manually from https://github.com/asciinema/agg)", err)
	}
	return target, nil
}

func downloadVerified(url, wantSum, dir, target string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected HTTP status %s", resp.Status)
	}

	tmp, err := os.CreateTemp(dir, "agg-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), resp.Body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != wantSum {
		return fmt.Errorf("checksum mismatch (got %s)", got)
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}

// ConvertCastToGIF renders an asciicast file to a GIF using agg.
func ConvertCastToGIF(castPath, gifPath string, status io.Writer) error {
	return convertCastToGIF(castPath, gifPath, status, nil)
}

// ConvertCastToGIFWithHold preserves the final idle time, up to agg's default
// five-second idle limit, without adding its default three-second final frame.
func ConvertCastToGIFWithHold(castPath, gifPath string, status io.Writer, hold time.Duration) error {
	if hold < 0 {
		return fmt.Errorf("GIF final hold must not be negative")
	}
	// agg can misrender very short final frames at its default frame rate.
	duration := max(50*time.Millisecond, min(hold, 5*time.Second))
	return convertCastToGIF(castPath, gifPath, status, &duration)
}

func convertCastToGIF(castPath, gifPath string, status io.Writer, lastFrameDuration *time.Duration) error {
	agg, err := EnsureAgg(status)
	if err != nil {
		return err
	}
	fmt.Fprintf(status, "Rendering %s...\n", gifPath)
	var args []string
	if lastFrameDuration != nil {
		args = append(args, "--last-frame-duration", strconv.FormatFloat(lastFrameDuration.Seconds(), 'f', 3, 64))
	}
	args = append(args, castPath, gifPath)
	cmd := exec.Command(agg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = io.MultiWriter(os.Stderr, &stderr)
	if err := cmd.Run(); err != nil {
		if strings.Contains(stderr.String(), "no faces matching font family options") {
			return fmt.Errorf("GIF renderer could not find a matching font; install a monospace font such as DejaVu Sans Mono (Debian/Ubuntu: sudo apt install fonts-dejavu-core): %w", err)
		}
		return err
	}
	return nil
}
