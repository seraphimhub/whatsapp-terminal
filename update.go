package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/term"
)

const (
	releasesAPI   = "https://api.github.com/repos/seraphimhub/whatsapp-terminal/releases/latest"
	maxUpdateSize = 200 << 20 // 200 MB
)

var (
	releasesAPIURL   = releasesAPI
	updateNotice     atomic.Value
	updateExecutable = currentExecutable
	updateAssetName  = defaultAssetName
	updateYes        bool
)

type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type releaseInfo struct {
	TagName string         `json:"tag_name"`
	HTMLURL string         `json:"html_url"`
	Body    string         `json:"body"`
	Assets  []releaseAsset `json:"assets"`
}

func currentExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return exe, nil
}

func defaultAssetName() string {
	return fmt.Sprintf("wa-linux-%s", runtime.GOARCH)
}

func currentUpdateNotice() string {
	if v := updateNotice.Load(); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func normalizeVersion(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	return s
}

// compareVersions compares dotted numeric versions such as 0.4.1.
func compareVersions(a, b string) (int, bool) {
	as := strings.Split(normalizeVersion(a), ".")
	bs := strings.Split(normalizeVersion(b), ".")
	if len(as) == 0 || len(bs) == 0 {
		return 0, false
	}
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		var err error
		if i < len(as) {
			av, err = strconv.Atoi(as[i])
			if err != nil {
				return 0, false
			}
		}
		if i < len(bs) {
			bv, err = strconv.Atoi(bs[i])
			if err != nil {
				return 0, false
			}
		}
		if av < bv {
			return -1, true
		}
		if av > bv {
			return 1, true
		}
	}
	return 0, true
}

func isNewerVersion(latest, current string) bool {
	cmp, ok := compareVersions(latest, current)
	return ok && cmp > 0
}

func fetchLatestRelease(ctx context.Context) (*releaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesAPIURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "whatsapp-terminal")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API: %s", resp.Status)
	}
	var rel releaseInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, fmt.Errorf("GitHub API: tag rilis kosong")
	}
	return &rel, nil
}

// checkUpdate compares the running version with the latest published release.
func checkUpdate(ctx context.Context) (available bool, current, latest string) {
	current = version
	rel, err := fetchLatestRelease(ctx)
	if err != nil {
		return false, current, ""
	}
	latest = strings.TrimSpace(rel.TagName)
	return isNewerVersion(latest, current), current, latest
}

// checkUpdateAtStart runs in the background. It stores a notice when a newer
// release exists on GitHub and logs it.
func checkUpdateAtStart() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ok, _, latest := checkUpdate(ctx)
	if !ok {
		return
	}
	notice := fmt.Sprintf("Update tersedia (%s). Jalankan ./wa --update", latest)
	updateNotice.Store(notice)
	logInfo("%s", notice)
	if !tuiOn.Load() {
		fmt.Println(notice)
	}
	notify(refreshMsg{})
}

func findAsset(assets []releaseAsset, name string) (releaseAsset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return releaseAsset{}, false
}

// validReleaseURL only accepts HTTPS downloads from the official repository
// or GitHub's release CDN. Loopback HTTP is allowed for local tests.
func validReleaseURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return u.Scheme == "http" || u.Scheme == "https"
	}
	if u.Scheme != "https" {
		return false
	}
	switch host {
	case "github.com":
		return strings.HasPrefix(u.EscapedPath(), "/seraphimhub/whatsapp-terminal/releases/")
	case "api.github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com", "github-releases.githubusercontent.com":
		return true
	}
	return false
}

func fetchChecksums(ctx context.Context, assetURL string) (string, error) {
	if !validReleaseURL(assetURL) {
		return "", fmt.Errorf("url checksums tidak valid")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "whatsapp-terminal")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unduh checksums: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func checksumFor(text, name string) (string, bool) {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		got := strings.TrimPrefix(fields[1], "*")
		if got == name {
			return fields[0], true
		}
	}
	return "", false
}

func downloadAsset(ctx context.Context, asset releaseAsset, dst *os.File) (string, error) {
	if !validReleaseURL(asset.BrowserDownloadURL) {
		return "", fmt.Errorf("url unduhan tidak valid")
	}
	if asset.Size > maxUpdateSize {
		return "", fmt.Errorf("ukuran file terlalu besar")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "whatsapp-terminal")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unduh binary: %s", resp.Status)
	}
	hasher := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, hasher), io.LimitReader(resp.Body, maxUpdateSize+1))
	if err != nil {
		return "", err
	}
	if n > maxUpdateSize {
		return "", fmt.Errorf("ukuran file terlalu besar")
	}
	if n == 0 {
		return "", fmt.Errorf("file unduhan kosong")
	}
	if asset.Size > 0 && n != asset.Size {
		return "", fmt.Errorf("ukuran file tidak sesuai (%d != %d)", n, asset.Size)
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// runSelfUpdate downloads the latest release binary for this platform,
// verifies its checksum, and replaces the running binary.
func stdinIsTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

func confirmUpdate(rel *releaseInfo, assetName string) bool {
	if updateYes {
		return true
	}
	if rel.Body != "" {
		fmt.Printf("Changelog %s:\n%s\n\n", rel.TagName, strings.TrimSpace(rel.Body))
	}
	fmt.Printf("Update v%s -> %s (%s) akan diunduh dan diverifikasi.\n", version, rel.TagName, assetName)
	if !stdinIsTerminal() {
		return true
	}
	fmt.Print("Lanjutkan update? [y/N]: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return false
	}
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "ya" || line == "yes"
}

// verifyBinaryVersion runs the verified temporary binary with --version before
// it replaces the running binary. Text test fixtures are skipped.
func verifyBinaryVersion(path, tag string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	header := make([]byte, 4)
	n, _ := io.ReadFull(f, header)
	f.Close()
	isELF := n >= 4 && header[0] == 0x7f && header[1] == 'E' && header[2] == 'L' && header[3] == 'F'
	isPE := n >= 2 && header[0] == 'M' && header[1] == 'Z'
	if !isELF && !isPE {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return fmt.Errorf("binary baru tidak bisa dijalankan: %w", err)
	}
	want := normalizeVersion(tag)
	if !strings.Contains(string(out), want) {
		return fmt.Errorf("versi binary baru tidak cocok dengan rilis %s", tag)
	}
	return nil
}

func runSelfUpdate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rel, err := fetchLatestRelease(ctx)
	if err != nil {
		return fmt.Errorf("gagal cek rilis terbaru: %w", err)
	}
	if !isNewerVersion(rel.TagName, version) {
		fmt.Printf("Sudah memakai versi terbaru (v%s).\n", version)
		return nil
	}
	assetName := updateAssetName()
	asset, ok := findAsset(rel.Assets, assetName)
	if !ok {
		return fmt.Errorf("rilis %s tidak punya binary %s untuk linux/%s", rel.TagName, assetName, runtime.GOARCH)
	}
	if !confirmUpdate(rel, assetName) {
		fmt.Println("Update dibatalkan.")
		return nil
	}
	checksums, ok := findAsset(rel.Assets, "checksums.txt")
	if !ok {
		return fmt.Errorf("rilis %s tidak punya checksums.txt", rel.TagName)
	}
	sumText, err := fetchChecksums(ctx, checksums.BrowserDownloadURL)
	if err != nil {
		return err
	}
	want, ok := checksumFor(sumText, assetName)
	if !ok {
		return fmt.Errorf("checksums.txt tidak memuat %s", assetName)
	}

	exe, err := updateExecutable()
	if err != nil {
		return fmt.Errorf("tidak bisa menemukan path binary: %w", err)
	}
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".wa-update-*")
	if err != nil {
		return fmt.Errorf("gagal membuat file sementara: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	fmt.Printf("Mengunduh %s (%s)...\n", rel.TagName, assetName)
	got, err := downloadAsset(ctx, asset, tmp)
	if err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		cleanup()
		return fmt.Errorf("gagal atur izin file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("gagal menyimpan file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("gagal menutup file: %w", err)
	}
	if !strings.EqualFold(got, want) {
		_ = os.Remove(tmpName)
		return fmt.Errorf("checksum tidak cocok; update dibatalkan")
	}
	if err := verifyBinaryVersion(tmpName, rel.TagName); err != nil {
		_ = os.Remove(tmpName)
		return err
	}

	// Keep the previous binary as a backup. If replacing fails, restore it.
	backup := exe + ".bak"
	_ = os.Remove(backup)
	hadBackup := false
	if err := os.Rename(exe, backup); err == nil {
		hadBackup = true
	}
	if err := os.Rename(tmpName, exe); err != nil {
		_ = os.Remove(tmpName)
		if hadBackup {
			_ = os.Rename(backup, exe)
		}
		return fmt.Errorf("gagal mengganti binary: %w", err)
	}
	fmt.Println("Update selesai ke " + rel.TagName + ". Binary lama disimpan sebagai " + filepath.Base(backup) + ". Jalankan ulang ./wa.")
	return nil
}
