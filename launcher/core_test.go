package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkZip(t *testing.T, files map[string]string) []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for n, c := range files {
		f, _ := w.Create(n)
		f.Write([]byte(c))
	}
	w.Close()
	return b.Bytes()
}

func serve(t *testing.T, ver int, z []byte, nparts int, badSha bool) *httptest.Server {
	sum := sha256.Sum256(z)
	sha := hex.EncodeToString(sum[:])
	if badSha {
		sha = strings.Repeat("0", 64)
	}
	parts := []string{}
	files := map[string][]byte{}
	step := (len(z) + nparts - 1) / nparts
	for i := 0; i < nparts; i++ {
		a, e := i*step, (i+1)*step
		if e > len(z) {
			e = len(z)
		}
		name := "app-dist/app.zip.00" + string(rune('1'+i))
		parts = append(parts, name)
		files["/"+name] = z[a:e]
	}
	rm := Remote{App: ver, Size: int64(len(z)), Sha256: sha, Parts: parts, Exe: "낚시동.exe", Launcher: 1}
	j, _ := json.Marshal(rm)
	files["/app-version.json"] = j
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := files[r.URL.Path]; ok {
			w.Write(b)
			return
		}
		w.WriteHeader(404)
	}))
}

func doUpdate(t *testing.T, dir string) error {
	rm, err := fetchRemote()
	if err != nil {
		return err
	}
	tmp := dir + ".download"
	defer os.Remove(tmp)
	if err := download(rm, tmp, func(int64, int64) {}); err != nil {
		return err
	}
	return install(dir, tmp, rm.App, func(int, int) {})
}

func TestInstallAndUpdate(t *testing.T) {
	base := t.TempDir()
	dir := installDirFor(base)
	if filepath.Base(dir) != appFolderName {
		t.Fatal("installDirFor")
	}
	// v1 설치
	s1 := serve(t, 1, mkZip(t, map[string]string{"낚시동.exe": "v1", "resources/app.asar": "a1", "locales/ko.pak": "k"}), 3, false)
	remoteBase = s1.URL + "/"
	if err := doUpdate(t, dir); err != nil {
		t.Fatal(err)
	}
	s1.Close()
	if installedVersion(dir) != 1 {
		t.Fatal("ver1")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "낚시동.exe")); string(b) != "v1" {
		t.Fatal("exe1")
	}
	// v2 업데이트: 파일이 바뀌고, 사라진 파일은 없어져야 해요
	s2 := serve(t, 2, mkZip(t, map[string]string{"낚시동.exe": "v2", "resources/app.asar": "a2"}), 2, false)
	remoteBase = s2.URL + "/"
	if err := doUpdate(t, dir); err != nil {
		t.Fatal(err)
	}
	s2.Close()
	if installedVersion(dir) != 2 {
		t.Fatal("ver2")
	}
	if _, err := os.Stat(filepath.Join(dir, "locales/ko.pak")); err == nil {
		t.Fatal("old file kept")
	}
	if _, err := os.Stat(dir + ".old"); err == nil {
		t.Fatal("old dir left")
	}
	// sha 틀리면 설치하지 않아요
	s3 := serve(t, 3, mkZip(t, map[string]string{"낚시동.exe": "v3"}), 1, true)
	remoteBase = s3.URL + "/"
	if err := doUpdate(t, dir); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatal("expected sha error", err)
	}
	s3.Close()
	if installedVersion(dir) != 2 {
		t.Fatal("bad sha changed install")
	}
}

func TestForeignAndZipSlip(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, appFolderName)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "내 문서.txt"), []byte("x"), 0o644)
	if !foreignDir(dir) {
		t.Fatal("foreign")
	}
	s := serve(t, 1, mkZip(t, map[string]string{"낚시동.exe": "v1"}), 1, false)
	remoteBase = s.URL + "/"
	if err := doUpdate(t, dir); err != errForeign {
		t.Fatal("expected foreign", err)
	}
	s.Close()
	if b, _ := os.ReadFile(filepath.Join(dir, "내 문서.txt")); string(b) != "x" {
		t.Fatal("touched user file")
	}
	// ../ 경로가 든 압축 파일은 거부
	d2 := filepath.Join(base, "x", appFolderName)
	s2 := serve(t, 1, mkZip(t, map[string]string{"../evil.txt": "e"}), 1, false)
	remoteBase = s2.URL + "/"
	if err := doUpdate(t, d2); err == nil {
		t.Fatal("zip slip accepted")
	}
	s2.Close()
	if _, err := os.Stat(filepath.Join(base, "x", "evil.txt")); err == nil {
		t.Fatal("evil written")
	}
}

func TestConfig(t *testing.T) {
	c := loadConfig()
	if c.InstallDir == "" {
		t.Fatal("default")
	}
}
