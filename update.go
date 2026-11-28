package main

// The panel's update button: ask GitHub for the newest release, and when the
// user says yes, fetch that release's mimic.exe, swap it in once this process
// has exited, and start the new one.
//
// Windows will not let a running exe be overwritten, but the swap script can
// wait for this process to end and then move the new file into place. That is
// why applying an update ends with the app closing and reopening itself.

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"mimic/internal/upd"
)

// version is stamped by build.sh from the newest git tag.
var version = "dev"

type releaseInfo struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Newer   bool   `json:"newer"`
	URL     string `json:"url"`
	ExeURL  string `json:"exeUrl"`
}

var github = &http.Client{Timeout: 25 * time.Second}

// checkForUpdate compares this build with the newest GitHub release. It reads
// the release page's redirect rather than api.github.com: the redirect has no
// per-IP quota, so a check never fails because of someone else's requests.
func checkForUpdate() (releaseInfo, error) {
	info := releaseInfo{Current: version}

	req, err := http.NewRequest(http.MethodGet, upd.ReleasesLatest, nil)
	if err != nil {
		return info, err
	}
	req.Header.Set("user-agent", "mimic-app")

	// The answer we want is the redirect itself, so don't follow it.
	client := &http.Client{
		Timeout: 25 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(req)
	if err != nil {
		return info, fmt.Errorf("couldn't reach GitHub: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 300 || res.StatusCode >= 400 {
		return info, fmt.Errorf("GitHub answered %d", res.StatusCode)
	}

	tag := upd.TagFromURL(res.Header.Get("Location"))
	if tag == "" {
		return info, fmt.Errorf("GitHub didn't say which release is newest")
	}

	info.Latest = tag
	info.URL = upd.PageURL(tag)
	info.Newer = upd.Newer(version, tag)
	if info.Newer {
		info.ExeURL = upd.ExeURL(tag)
	}
	return info, nil
}

// applyUpdate downloads the release's exe, hands it to a swap script and ends
// this process so the script can replace it and relaunch. Only Mimic release
// links are accepted, and the download has to look like a Windows program.
func applyUpdate(exeURL string) error {
	if !strings.HasPrefix(exeURL, upd.ReleasePrefix) {
		return fmt.Errorf("that isn't a Mimic release link")
	}

	target, err := os.Executable()
	if err != nil {
		return fmt.Errorf("couldn't find this exe: %w", err)
	}
	if target, err = filepath.Abs(target); err != nil {
		return err
	}

	dir := filepath.Join(os.TempDir(), "mimic-update")
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		dir = filepath.Join(local, "Mimic", "update")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("couldn't make room for the update: %w", err)
	}
	fresh := filepath.Join(dir, "mimic-new.exe")

	res, err := github.Get(exeURL)
	if err != nil {
		return fmt.Errorf("couldn't download the update: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the download failed (%d)", res.StatusCode)
	}

	out, err := os.Create(fresh)
	if err != nil {
		return fmt.Errorf("couldn't write the download: %w", err)
	}
	written, copyErr := io.Copy(out, io.LimitReader(res.Body, 80<<20))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(fresh)
		return fmt.Errorf("the download was cut off")
	}
	if written < 1<<20 {
		os.Remove(fresh)
		return fmt.Errorf("the download was too small to be Mimic")
	}
	if err := checkWindowsBinary(fresh); err != nil {
		os.Remove(fresh)
		return err
	}

	script := filepath.Join(dir, "swap.bat")
	if err := os.WriteFile(script, []byte(swapScript(fresh, target)), 0o644); err != nil {
		return fmt.Errorf("couldn't write the swap script: %w", err)
	}

	cmd := exec.Command("cmd", "/c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("couldn't start the swap: %w", err)
	}

	// The script is waiting for this pid to go away before it can move the file.
	go func() {
		time.Sleep(900 * time.Millisecond)
		os.Exit(0)
	}()
	return nil
}

// checkWindowsBinary rejects anything that isn't a PE image, so a captive
// portal's HTML page can never be swapped in for the exe.
func checkWindowsBinary(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	head := make([]byte, 2)
	if _, err := io.ReadFull(file, head); err != nil || string(head) != "MZ" {
		return fmt.Errorf("the download wasn't a Windows program")
	}
	return nil
}

// swapScript retries the move until Windows releases the running exe, then
// starts the new one and deletes itself.
func swapScript(fresh, target string) string {
	return fmt.Sprintf(`@echo off
setlocal
set /a tries=0
:wait
move /y "%s" "%s" >nul 2>&1
if not errorlevel 1 goto done
set /a tries+=1
if %%tries%% GEQ 90 goto giveup
ping -n 2 127.0.0.1 >nul
goto wait
:done
start "" "%s"
:giveup
del "%%~f0"
`, fresh, target, target)
}
