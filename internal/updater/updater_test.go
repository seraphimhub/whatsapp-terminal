package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wa/internal/config"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"v0.5.0", "0.4.0", 1, true},
		{"0.4.0", "v0.4.0", 0, true},
		{"0.4.1", "0.4.0", 1, true},
		{"0.4.0", "0.4.1", -1, true},
		{"1.0", "1.0.0", 0, true},
		{"bad", "0.4.0", 0, false},
	}
	for _, c := range cases {
		got, ok := CompareVersions(c.a, c.b)
		if got != c.want || ok != c.ok {
			t.Errorf("CompareVersions(%q,%q) = %d,%v; want %d,%v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
}

func TestCheckUpdateUsesLatestRelease(t *testing.T) {
	tag := "v9.9.9"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			if r.Header.Get("User-Agent") == "" {
				t.Error("missing User-Agent header")
			}
			http.Redirect(w, r, "/seraphimhub/whatsapp-terminal/releases/tag/"+tag, http.StatusFound)
		case "/seraphimhub/whatsapp-terminal/releases/tag/" + tag:
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()
	ok, current, latest := CheckUpdate(context.Background())
	if !ok || current != config.Version || latest != tag {
		t.Fatalf("expected update, got ok=%v current=%q latest=%q", ok, current, latest)
	}
}

func TestCheckUpdateUpToDate(t *testing.T) {
	tag := "v" + config.Version
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			http.Redirect(w, r, "/seraphimhub/whatsapp-terminal/releases/tag/"+tag, http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()
	ok, _, _ := CheckUpdate(context.Background())
	if ok {
		t.Fatal("expected no update when release equals current version")
	}
}

func TestCheckUpdateSilentOnError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()
	ok, current, latest := CheckUpdate(context.Background())
	if ok || current != config.Version || latest != "" {
		t.Fatalf("expected silent failure, got ok=%v current=%q latest=%q", ok, current, latest)
	}
}

func TestCheckUpdateFallsBackToAPI(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			http.Error(w, "down", http.StatusInternalServerError)
		case "/api":
			_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","assets":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()
	ok, _, latest := CheckUpdate(context.Background())
	if !ok || latest != "v9.9.9" {
		t.Fatalf("expected API fallback update, got ok=%v latest=%q", ok, latest)
	}
}

func TestCheckUpdateAtStartShowsNotice(t *testing.T) {
	tag := "v9.9.9"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			http.Redirect(w, r, "/seraphimhub/whatsapp-terminal/releases/tag/"+tag, http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()
	var got string
	notified := false
	CheckAtStart(Hooks{
		TUIOn:     func() bool { return true },
		SetNotice: func(s string) { got = s },
		Notify:    func() { notified = true },
	})
	if !strings.Contains(got, tag) || !notified {
		t.Fatalf("startup notice missing: %q notified=%v", got, notified)
	}
}

func TestReleaseFromTagUsesLinuxAsset(t *testing.T) {
	oldAsset, oldDownload := updateAssetName, releasesDownloadURL
	updateAssetName = func() string { return "wa-linux-amd64" }
	releasesDownloadURL = releasesDownloadBase
	defer func() { updateAssetName, releasesDownloadURL = oldAsset, oldDownload }()
	rel := releaseFromTag("v9.9.9")
	if rel.TagName != "v9.9.9" {
		t.Fatalf("unexpected tag: %q", rel.TagName)
	}
	asset, ok := findAsset(rel.Assets, "wa-linux-amd64")
	if !ok || !ValidReleaseURL(asset.BrowserDownloadURL) {
		t.Fatalf("missing or invalid Linux asset: %+v ok=%v", asset, ok)
	}
	checksums, ok := findAsset(rel.Assets, "checksums.txt")
	if !ok || !ValidReleaseURL(checksums.BrowserDownloadURL) {
		t.Fatalf("missing or invalid checksums: %+v ok=%v", checksums, ok)
	}
}

func TestChecksumFor(t *testing.T) {
	text := "abc123  wa-linux-amd64\ndef456 *wa-linux-arm64\n"
	if got, ok := checksumFor(text, "wa-linux-amd64"); !ok || got != "abc123" {
		t.Fatalf("unexpected result: %q %v", got, ok)
	}
	if got, ok := checksumFor(text, "wa-linux-arm64"); !ok || got != "def456" {
		t.Fatalf("unexpected result: %q %v", got, ok)
	}
	if _, ok := checksumFor(text, "other"); ok {
		t.Fatal("unknown file should not match")
	}
}

func TestDefaultAssetNameIsLinux(t *testing.T) {
	if got := defaultAssetName(); !strings.HasPrefix(got, "wa-linux-") {
		t.Fatalf("asset name should be Linux only, got %q", got)
	}
}

func updateTestServer(t *testing.T, tag, assetName, content string, checksumOverride string) (*httptest.Server, *int) {
	t.Helper()
	hits := 0
	var ts *httptest.Server
	sum := sha256.Sum256([]byte(content))
	digest := hex.EncodeToString(sum[:])
	if checksumOverride != "" {
		digest = checksumOverride
	}
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			hits++
			fmt.Fprintf(w, `{"tag_name":%q,"assets":[`+
				`{"name":%q,"browser_download_url":%q,"size":%d},`+
				`{"name":"checksums.txt","browser_download_url":%q,"size":64}]}`,
				tag, assetName, ts.URL+"/download", len(content), ts.URL+"/checksums")
		case "/checksums":
			hits++
			fmt.Fprintf(w, "%s  %s\n", digest, assetName)
		case "/download":
			hits++
			_, _ = w.Write([]byte(content))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts, &hits
}

func setupUpdateTarget(t *testing.T, oldContent string) (exe, assetName string) {
	t.Helper()
	dir := t.TempDir()
	exe = filepath.Join(dir, "wa")
	if err := os.WriteFile(exe, []byte(oldContent), 0o755); err != nil {
		t.Fatal(err)
	}
	assetName = "wa-test-amd64"
	oldAPI := releasesAPIURL
	oldExe := updateExecutable
	oldName := updateAssetName
	releasesAPIURL = ""
	updateExecutable = func() (string, error) { return exe, nil }
	updateAssetName = func() string { return assetName }
	t.Cleanup(func() {
		releasesAPIURL = oldAPI
		updateExecutable = oldExe
		updateAssetName = oldName
	})
	return exe, assetName
}

func TestRunSelfUpdateReplacesBinary(t *testing.T) {
	exe, assetName := setupUpdateTarget(t, "old-binary")
	ts, _ := updateTestServer(t, "v9.9.9", assetName, "new-binary", "")
	releasesAPIURL = ts.URL + "/release"

	if err := RunSelfUpdate(); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	got, err := os.ReadFile(exe)
	if err != nil || string(got) != "new-binary" {
		t.Fatalf("binary not replaced: %q err=%v", got, err)
	}
	backup, err := os.ReadFile(exe + ".bak")
	if err != nil || string(backup) != "old-binary" {
		t.Fatalf("backup missing or wrong: %q err=%v", backup, err)
	}
	entries, _ := os.ReadDir(filepath.Dir(exe))
	if len(entries) != 2 {
		t.Fatalf("unexpected leftover files: %v", entries)
	}
}

func TestRunSelfUpdateRejectsChecksumMismatch(t *testing.T) {
	exe, assetName := setupUpdateTarget(t, "old-binary")
	ts, _ := updateTestServer(t, "v9.9.9", assetName, "new-binary", strings.Repeat("0", 64))
	releasesAPIURL = ts.URL + "/release"

	if err := RunSelfUpdate(); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("expected checksum error, got %v", err)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "old-binary" {
		t.Fatalf("binary should not change on checksum mismatch: %q", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(exe))
	if len(entries) != 1 {
		t.Fatalf("temp file should be removed: %v", entries)
	}
}

func TestRunSelfUpdateUpToDate(t *testing.T) {
	exe, assetName := setupUpdateTarget(t, "old-binary")
	ts, hits := updateTestServer(t, "v"+config.Version, assetName, "new-binary", "")
	releasesAPIURL = ts.URL + "/release"

	if err := RunSelfUpdate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *hits != 1 {
		t.Fatalf("should only fetch release metadata, got %d requests", *hits)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "old-binary" {
		t.Fatalf("binary should not change: %q", got)
	}
}

func TestRunSelfUpdateMissingAsset(t *testing.T) {
	_, _ = setupUpdateTarget(t, "old-binary")
	ts, _ := updateTestServer(t, "v9.9.9", "wa-other-arch", "new-binary", "")
	releasesAPIURL = ts.URL + "/release"

	if err := RunSelfUpdate(); err == nil || !strings.Contains(err.Error(), "tidak punya binary") {
		t.Fatalf("expected missing asset error, got %v", err)
	}
}

func TestCheckUpdateOldVersionsDetectNewer(t *testing.T) {
	tag := "v9.9.9"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			http.Redirect(w, r, "/seraphimhub/whatsapp-terminal/releases/tag/"+tag, http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()
	for _, current := range []string{"v0.5.0", "v0.6.0", "v0.6.1", "v0.7.0"} {
		if !IsNewerVersion(tag, current) {
			t.Fatalf("%s should detect %s", current, tag)
		}
	}
	if IsNewerVersion(tag, tag) {
		t.Fatal("the latest tag should not detect an update to itself")
	}
}

func TestCheckUpdateRedirectWorksWhenAPI403(t *testing.T) {
	tag := "v9.9.9"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			http.Redirect(w, r, "/seraphimhub/whatsapp-terminal/releases/tag/"+tag, http.StatusFound)
		case "/api":
			http.Error(w, "rate limit", http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()
	ok, _, latest := CheckUpdate(context.Background())
	if !ok || latest != tag {
		t.Fatalf("redirect should win on API 403: ok=%v latest=%q", ok, latest)
	}
}

func TestCheckUpdateBothMethodsFail(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusForbidden)
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()
	ok, current, latest := CheckUpdate(context.Background())
	if ok || latest != "" || current != config.Version {
		t.Fatalf("expected silent failure, got ok=%v latest=%q", ok, latest)
	}
	var got string
	CheckAtStart(Hooks{TUIOn: func() bool { return true }, SetNotice: func(s string) { got = s }})
	if got != "" {
		t.Fatalf("no notice should be shown on failure, got %q", got)
	}
}

func TestUpdateURLRestriction(t *testing.T) {
	good := []string{
		"https://github.com/seraphimhub/whatsapp-terminal/releases/download/v0.6.0/wa-linux-amd64",
		"https://objects.githubusercontent.com/foo",
		"http://127.0.0.1:1234/download",
	}
	for _, u := range good {
		if !ValidReleaseURL(u) {
			t.Errorf("expected valid: %s", u)
		}
	}
	bad := []string{
		"http://github.com/seraphimhub/whatsapp-terminal/releases/download/x",
		"https://evil.example.com/wa-linux-amd64",
		"https://github.com/other/repo/releases/download/x",
		"file:///etc/passwd",
	}
	for _, u := range bad {
		if ValidReleaseURL(u) {
			t.Errorf("expected invalid: %s", u)
		}
	}
}

func TestCheckAtStartUpToDateDoesNotNotify(t *testing.T) {
	tag := "v" + config.Version
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			http.Redirect(w, r, "/seraphimhub/whatsapp-terminal/releases/tag/"+tag, http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()
	notified := false
	CheckAtStart(Hooks{
		TUIOn:     func() bool { return true },
		SetNotice: func(string) { t.Error("notice shown for current version") },
		Notify:    func() { notified = true },
	})
	if notified {
		t.Fatal("TUI should not refresh when already up to date")
	}
}

func TestCheckAtStartBannerWhenTUIRunning(t *testing.T) {
	tag := "v9.9.9"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			http.Redirect(w, r, "/seraphimhub/whatsapp-terminal/releases/tag/"+tag, http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	oldLatest, oldAPI := releasesLatestURL, releasesAPIURL
	releasesLatestURL, releasesAPIURL = ts.URL+"/latest", ts.URL+"/api"
	defer func() { releasesLatestURL, releasesAPIURL = oldLatest, oldAPI }()

	var notice string
	refreshed := false
	printed := false
	CheckAtStart(Hooks{
		TUIOn:     func() bool { return true },
		SetNotice: func(s string) { notice = s },
		Notify:    func() { refreshed = true },
		Print:     func(string) { printed = true },
	})
	if !strings.Contains(notice, tag) || !refreshed {
		t.Fatalf("banner/refresh missing: notice=%q refreshed=%v", notice, refreshed)
	}
	if printed {
		t.Fatal("notice should not be printed to stdout while TUI is running")
	}

	var printedNotice string
	CheckAtStart(Hooks{
		TUIOn: func() bool { return false },
		Print: func(s string) { printedNotice = s },
	})
	if !strings.Contains(printedNotice, tag) {
		t.Fatalf("startup print notice missing: %q", printedNotice)
	}
}

func TestSetYesSkipsConfirmation(t *testing.T) {
	SetYes(true)
	defer SetYes(false)
	rel := &releaseInfo{TagName: "v9.9.9"}
	if !confirmUpdate(rel, "wa-linux-amd64") {
		t.Fatal("--yes should approve update without prompt")
	}
}
