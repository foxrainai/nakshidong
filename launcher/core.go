// 낚시동 런처 — 설치·업데이트 핵심 로직 (Windows 화면과 분리돼 있어서 리눅스에서도 테스트할 수 있어요)
package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const launcherVersion = 1
const appFolderName = "낚시동"

var remoteBase = "https://raw.githubusercontent.com/foxrainai/nakshidong/main/"

func init() {
	if v := os.Getenv("NAKSHIDONG_REMOTE"); strings.HasPrefix(v, "http") {
		remoteBase = v // 테스트용
	}
}

// app-version.json
type Remote struct {
	App         int      `json:"app"`
	Size        int64    `json:"size"`
	Sha256      string   `json:"sha256"`
	Parts       []string `json:"parts"`
	Exe         string   `json:"exe"`
	Launcher    int      `json:"launcher"`
	LauncherURL string   `json:"launcherUrl"`
	Note        string   `json:"note"`
}

type Config struct {
	InstallDir string `json:"installDir"`
}

var errLocked = errors.New("locked")
var errForeign = errors.New("foreign")

func exeDir() string {
	p, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(p)
}

func cfgPaths() []string {
	l := []string{filepath.Join(exeDir(), "launcher.json")}
	if a := os.Getenv("APPDATA"); a != "" {
		l = append(l, filepath.Join(a, "NakshidongLauncher", "launcher.json"))
	}
	return l
}

func defaultInstallDir() string { return filepath.Join(exeDir(), appFolderName) }

func loadConfig() Config {
	for _, p := range cfgPaths() {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var c Config
		if json.Unmarshal(b, &c) == nil && c.InstallDir != "" {
			return c
		}
	}
	return Config{InstallDir: defaultInstallDir()}
}

func saveConfig(c Config) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	var last error
	for _, p := range cfgPaths() {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err == nil {
			return nil
		} else {
			last = err
		}
	}
	return last
}

// 사용자가 고른 폴더 안에 "낚시동" 폴더를 만들어 설치해요 (이미 이름이 낚시동이면 그대로)
func installDirFor(picked string) string {
	if strings.EqualFold(filepath.Base(picked), appFolderName) {
		return picked
	}
	return filepath.Join(picked, appFolderName)
}

func installedVersion(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, "app-version.txt"))
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

// 설치 폴더가 비어 있지 않고 낚시동 설치도 아니면 건드리지 않아요
func foreignDir(dir string) bool {
	if installedVersion(dir) > 0 {
		return false
	}
	ents, err := os.ReadDir(dir)
	return err == nil && len(ents) > 0
}

var client = &http.Client{Timeout: 0}

func get(ctx context.Context, url string) (*http.Response, error) {
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url+sep+"t="+strconv.FormatInt(time.Now().UnixNano(), 36), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	r, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if r.StatusCode != 200 {
		r.Body.Close()
		return nil, fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return r, nil
}

func fetchRemote() (*Remote, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r, err := get(ctx, remoteBase+"app-version.json")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var rm Remote
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&rm); err != nil {
		return nil, err
	}
	if rm.App <= 0 || len(rm.Parts) == 0 || len(rm.Sha256) != 64 || rm.Size <= 0 || rm.Exe == "" || strings.ContainsAny(rm.Exe, `/\:`) {
		return nil, errors.New("bad app-version.json")
	}
	for _, p := range rm.Parts {
		if strings.Contains(p, "..") || strings.HasPrefix(p, "/") {
			return nil, errors.New("bad part path")
		}
	}
	return &rm, nil
}

type counter struct {
	n  int64
	fn func(int64)
}

func (c *counter) Write(p []byte) (int, error) { c.n += int64(len(p)); c.fn(c.n); return len(p), nil }

// 조각 파일들을 차례로 받아 하나로 이어 붙이고 sha256으로 검사해요
func download(rm *Remote, dst string, progress func(done, total int64)) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	cnt := &counter{fn: func(n int64) { progress(n, rm.Size) }}
	for _, p := range rm.Parts {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		r, err := get(ctx, remoteBase+p)
		if err != nil {
			cancel()
			return err
		}
		_, err = io.Copy(io.MultiWriter(f, h, cnt), r.Body)
		r.Body.Close()
		cancel()
		if err != nil {
			return err
		}
	}
	if cnt.n != rm.Size {
		return fmt.Errorf("size %d != %d", cnt.n, rm.Size)
	}
	if hex.EncodeToString(h.Sum(nil)) != strings.ToLower(rm.Sha256) {
		return errors.New("sha256 mismatch")
	}
	return f.Sync()
}

func extract(zipPath, dest string, progress func(done, total int)) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	root, _ := filepath.Abs(dest)
	for i, zf := range zr.File {
		name := filepath.FromSlash(zf.Name)
		target := filepath.Join(root, name)
		if target != root && !strings.HasPrefix(target, root+string(os.PathSeparator)) {
			return errors.New("bad zip path")
		}
		if zf.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
		progress(i+1, len(zr.File))
	}
	return nil
}

// 받은 압축 파일을 "설치폴더.new"에 풀고, 기존 설치와 바꿔치기해요
func install(dir, zipPath string, ver int, progress func(done, total int)) error {
	if foreignDir(dir) {
		return errForeign
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	nd, od := dir+".new", dir+".old"
	_ = os.RemoveAll(nd)
	if err := extract(zipPath, nd, progress); err != nil {
		_ = os.RemoveAll(nd)
		return err
	}
	_ = os.WriteFile(filepath.Join(nd, "app-version.txt"), []byte(strconv.Itoa(ver)), 0o644)
	if lp, err := os.Executable(); err == nil {
		_ = os.WriteFile(filepath.Join(nd, "launcher-path.txt"), []byte(lp), 0o644)
	}
	if _, err := os.Stat(dir); err == nil {
		_ = os.RemoveAll(od)
		if err := os.Rename(dir, od); err != nil {
			_ = os.RemoveAll(nd)
			return errLocked
		}
	}
	if err := os.Rename(nd, dir); err != nil {
		_ = os.Rename(od, dir)
		return err
	}
	_ = os.RemoveAll(od)
	return nil
}

func launchGame(dir, exe string) error {
	p := filepath.Join(dir, exe)
	if _, err := os.Stat(p); err != nil {
		return err
	}
	cmd := exec.Command(p)
	cmd.Dir = dir
	return cmd.Start()
}

func humanMB(n int64) string { return fmt.Sprintf("%.0fMB", float64(n)/1048576) }
