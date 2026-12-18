package updater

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
	"time"

	"golang.org/x/term"

	"wa/internal/config"
	"wa/internal/security"
)

const (
	releasesAPI          = "https://api.github.com/repos/seraphimhub/whatsapp-terminal/releases/latest"
	releasesLatestPage   = "https://github.com/seraphimhub/whatsapp-terminal/releases/latest"
	releasesDownloadBase = "https://github.com/seraphimhub/whatsapp-terminal/releases/download"
	maxUpdateSize        = 200 << 20 // 200 MB
)

var (
	releasesAPIURL      = releasesAPI
	releasesLatestURL   = releasesLatestPage
	releasesDownloadURL = releasesDownloadBase
	updateExecutable    = currentExecutable
	updateAssetName     = defaultAssetName
	updateYes           bool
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

// Hooks lets the updater report a notice and refresh the TUI without
// importing the UI package.
type Hooks struct {
	TUIOn     func() bool
	SetNotice func(string)
	Notify    func()
	Print     func(string)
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

func normalizeVersion(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	return s
}

// compareVersions compares dotted numeric versions such as 0.4.1.
func CompareVersions(a, b string) (int, bool) {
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

func IsNewerVersion(latest, current string) bool {
	cmp, ok := CompareVersions(latest, current)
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

// fetchLatestTag reads the release tag from GitHub's public releases/latest
// redirect. It does not use the GitHub API, which is limited to 60 requests
// per hour for unauthenticated clients.
func fetchLatestTag(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesLatestURL, nil)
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
		return "", fmt.Errorf("GitHub releases: %s", resp.Status)
	}
	if resp.Request == nil || resp.Request.URL == nil {
		return "", fmt.Errorf("GitHub releases: url akhir tidak diketahui")
	}
	path := resp.Request.URL.Path
	const marker = "/releases/tag/"
	i := strings.Index(path, marker)
	if i < 0 {
		return "", fmt.Errorf("GitHub releases: tag rilis tidak ditemukan")
	}
	tag, err := url.PathUnescape(strings.Trim(path[i+len(marker):], "/"))
	if err != nil || strings.TrimSpace(tag) == "" {
		return "", fmt.Errorf("GitHub releases: tag rilis kosong")
	}
	return strings.TrimSpace(tag), nil
}

// latestReleaseTag tries the public release page first and falls back to the
// API if the page cannot be read.
func latestReleaseTag(ctx context.Context) (string, error) {
	tag, err := fetchLatestTag(ctx)
	if err == nil {
		return tag, nil
	}
	rel, apiErr := fetchLatestRelease(ctx)
	if apiErr == nil {
		return strings.TrimSpace(rel.TagName), nil
	}
	return "", fmt.Errorf("halaman rilis: %v; API: %v", err, apiErr)
}

// CheckUpdate compares the running version with the latest published release.
func CheckUpdate(ctx context.Context) (available bool, current, latest string) {
	current = config.Version
	tag, err := latestReleaseTag(ctx)
	if err != nil {
		return false, current, ""
	}
	latest = strings.TrimSpace(tag)
	return IsNewerVersion(latest, current), current, latest
}

// checkUpdateAtStart runs in the background. It stores a notice when a newer
// release exists on GitHub and logs it.
func CheckAtStart(h Hooks) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	latest, err := latestReleaseTag(ctx)
	if err != nil {
		security.LogWarn("cek update gagal: %v", err)
		return
	}
	if !IsNewerVersion(latest, config.Version) {
		return
	}
	notice := fmt.Sprintf("Update tersedia (%s). Jalankan ./wa --update", latest)
	if h.SetNotice != nil {
		h.SetNotice(notice)
	}
	security.LogInfo("%s", notice)
	if h.TUIOn == nil || !h.TUIOn() {
		if h.Print != nil {
			h.Print(notice)
		} else {
			fmt.Println(notice)
		}
	}
	if h.Notify != nil {
		h.Notify()
	}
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
// ValidReleaseURL reports whether raw is an allowed official release URL.
func ValidReleaseURL(raw string) bool {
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
	if !ValidReleaseURL(assetURL) {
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
	if !ValidReleaseURL(asset.BrowserDownloadURL) {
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
	fmt.Printf("Update v%s -> %s (%s) akan diunduh dan diverifikasi.\n", config.Version, rel.TagName, assetName)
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

// releaseFromTag builds release metadata from GitHub's public download URLs so
// updates still work when the unauthenticated API is rate limited.
func releaseFromTag(tag string) *releaseInfo {
	asset := updateAssetName()
	base := strings.TrimRight(releasesDownloadURL, "/") + "/" + url.PathEscape(tag)
	return &releaseInfo{
		TagName: tag,
		HTMLURL: "https://github.com/seraphimhub/whatsapp-terminal/releases/tag/" + url.PathEscape(tag),
		Assets: []releaseAsset{
			{Name: asset, BrowserDownloadURL: base + "/" + asset},
			{Name: "checksums.txt", BrowserDownloadURL: base + "/checksums.txt"},
		},
	}
}

// SetYes controls whether self-update skips the confirmation prompt.
func SetYes(v bool) { updateYes = v }

func RunSelfUpdate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rel, err := fetchLatestRelease(ctx)
	if err != nil {
		tag, tagErr := fetchLatestTag(ctx)
		if tagErr != nil {
			return fmt.Errorf("gagal cek rilis terbaru: %w (halaman rilis: %v)", err, tagErr)
		}
		security.LogWarn("GitHub API gagal, memakai halaman rilis: %v", err)
		rel = releaseFromTag(tag)
	}
	if !IsNewerVersion(rel.TagName, config.Version) {
		fmt.Printf("Sudah memakai versi terbaru (v%s).\n", config.Version)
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
