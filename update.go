package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"
)

const (
	repoURL    = "https://github.com/seraphimhub/whatsapp-terminal.git"
	commitsAPI = "https://api.github.com/repos/seraphimhub/whatsapp-terminal/commits/main"
)

var (
	commitsAPIURL = commitsAPI
	updateNotice  atomic.Value
)

func currentUpdateNotice() string {
	if v := updateNotice.Load(); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// currentRevision returns the git commit of the running binary.
func currentRevision() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				return s.Value
			}
		}
	}
	if dir := updateRepoDir(); dir != "" {
		return gitRevision(dir)
	}
	return ""
}

func gitRevision(dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func latestRevisionFrom(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "whatsapp-terminal")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API: %s", resp.Status)
	}
	var data struct {
		SHA string `json:"sha"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", err
	}
	if data.SHA == "" {
		return "", fmt.Errorf("GitHub API: sha kosong")
	}
	return data.SHA, nil
}

func latestRevisionFromGit(ctx context.Context, url string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "ls-remote", url, "refs/heads/main").Output()
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return "", fmt.Errorf("git ls-remote: hasil kosong")
	}
	return fields[0], nil
}

// latestRevision tries the GitHub API first, then git ls-remote as a fallback
// so the update check still works when the API rate limit is hit.
func latestRevision(ctx context.Context) (string, error) {
	sha, err := latestRevisionFrom(ctx, commitsAPIURL)
	if err == nil {
		return sha, nil
	}
	sha, gerr := latestRevisionFromGit(ctx, repoURL)
	if gerr == nil {
		return sha, nil
	}
	return "", err
}

func sameRevision(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if len(a) < len(b) {
		return strings.HasPrefix(b, a)
	}
	return strings.HasPrefix(a, b)
}

// checkUpdate compares the running binary with the latest commit on main.
func checkUpdate(ctx context.Context) (available bool, current, latest string) {
	current = currentRevision()
	if current == "" {
		return false, "", ""
	}
	latest, err := latestRevision(ctx)
	if err != nil {
		return false, current, ""
	}
	if sameRevision(current, latest) {
		return false, current, latest
	}
	return true, current, latest
}

// checkUpdateAtStart runs in the background. It stores a notice when a newer
// commit exists on GitHub and logs it.
func checkUpdateAtStart() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ok, _, latest := checkUpdate(ctx)
	if !ok {
		return
	}
	short := latest
	if len(short) > 7 {
		short = short[:7]
	}
	notice := fmt.Sprintf("Update tersedia (%s). Jalankan ./wa --update", short)
	updateNotice.Store(notice)
	logInfo("%s", notice)
	if !tuiOn.Load() {
		fmt.Println(notice)
	}
	notify(refreshMsg{})
}

// updateRepoDir finds the git checkout that contains this project.
func updateRepoDir() string {
	var candidates []string
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, wd)
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		candidates = append(candidates, filepath.Dir(exe))
	}
	for _, dir := range candidates {
		if isRepoDir(dir) {
			return dir
		}
	}
	return ""
}

func isRepoDir(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return false
	}
	return true
}

// runSelfUpdate pulls the latest commit from GitHub and rebuilds the binary.
func runSelfUpdate() error {
	dir := updateRepoDir()
	if dir == "" {
		return fmt.Errorf("folder git whatsapp-terminal tidak ditemukan; jalankan dari hasil git clone")
	}
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git tidak ditemukan")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("go tidak ditemukan; pasang Go untuk build ulang")
	}
	// Refuse to update when the working tree has local changes so user edits
	// are never mixed with or lost by the update.
	statusOut, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		return fmt.Errorf("gagal memeriksa status git: %w", err)
	}
	if strings.TrimSpace(string(statusOut)) != "" {
		return fmt.Errorf("ada perubahan lokal yang belum di-commit; commit atau simpan dulu sebelum update")
	}
	fmt.Println("Mengambil update dari GitHub...")
	pull := exec.Command("git", "-C", dir, "pull", "--ff-only")
	pull.Stdout = os.Stdout
	pull.Stderr = os.Stderr
	pull.Stdin = os.Stdin
	if err := pull.Run(); err != nil {
		return fmt.Errorf("git pull gagal: %w", err)
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("tidak bisa menemukan path binary: %w", err)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	tmp := exe + ".new"
	fmt.Println("Build ulang binary...")
	build := exec.Command(goBin, "build", "-o", tmp, ".")
	build.Dir = dir
	build.Stdout = os.Stdout
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("build gagal: %w", err)
	}
	// Keep the previous binary as a backup. If replacing fails, restore it.
	backup := exe + ".bak"
	_ = os.Remove(backup)
	hadBackup := false
	if err := os.Rename(exe, backup); err == nil {
		hadBackup = true
	}
	if err := os.Rename(tmp, exe); err != nil {
		_ = os.Remove(tmp)
		if hadBackup {
			_ = os.Rename(backup, exe)
		}
		return fmt.Errorf("gagal mengganti binary: %w", err)
	}
	fmt.Println("Update selesai. Binary lama disimpan sebagai " + filepath.Base(backup) + ". Jalankan ulang ./wa.")
	return nil
}
