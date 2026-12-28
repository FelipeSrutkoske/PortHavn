package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func buildTestTarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{
		Name: name,
		Mode: 0o755,
		Size: int64(len(content)),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("WriteHeader: %v", err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar Close: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip Close: %v", err)
	}
	return buf.Bytes()
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "v0.1.0", 0},
		{"0.1.0", "v0.2.0", -1},
		{"v1.2.3", "1.2.2", 1},
		{"0.1.0-dev", "0.1.0", 0},
		{"0.9.9", "1.0.0", -1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestFetchAndInstallWithChecksum(t *testing.T) {
	newBin := []byte("#!/bin/sh\necho porthavn-v0.2.0\n")
	archiveName := "porthavn_0.2.0_linux_amd64.tar.gz"
	archiveBytes := buildTestTarGz(t, "porthavn", newBin)
	sum := sha256.Sum256(archiveBytes)
	checksumsTxt := []byte(hex.EncodeToString(sum[:]) + "  " + archiveName + "\n")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/FelipeSrutkoske/PortHavn/releases/latest":
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "v0.2.0",
				Assets: []Asset{
					{Name: archiveName, BrowserDownloadURL: srv.URL + "/download/" + archiveName},
					{Name: "checksums.txt", BrowserDownloadURL: srv.URL + "/download/checksums.txt"},
				},
			})
		case "/download/" + archiveName:
			_, _ = w.Write(archiveBytes)
		case "/download/checksums.txt":
			_, _ = w.Write(checksumsTxt)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient("FelipeSrutkoske/PortHavn")
	c.APIBase = srv.URL
	c.OS = "linux"
	c.Arch = "amd64"

	rel, err := c.FetchRelease(context.Background(), "")
	if err != nil {
		t.Fatalf("FetchRelease: %v", err)
	}
	if rel.TagName != "v0.2.0" {
		t.Fatalf("expected v0.2.0, got %s", rel.TagName)
	}

	archive, checksums, err := c.FindAsset(rel)
	if err != nil {
		t.Fatalf("FindAsset: %v", err)
	}

	dest := filepath.Join(t.TempDir(), "porthavn")
	if err := os.WriteFile(dest, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile old: %v", err)
	}

	if err := c.Install(context.Background(), archive, checksums, dest); err != nil {
		t.Fatalf("Install: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ReadFile new: %v", err)
	}
	if !bytes.Equal(got, newBin) {
		t.Fatalf("unexpected installed binary: %q", string(got))
	}
}

func TestVerifyChecksumRejectsTampered(t *testing.T) {
	err := VerifyChecksum("porthavn.tar.gz", []byte("tampered"), []byte("deadbeef  porthavn.tar.gz\n"))
	if err == nil {
		t.Fatal("expected checksum mismatch error")
	}
}

func TestRequireChecksumsBeforeDownload(t *testing.T) {
	client := NewClient(DefaultRepo)
	release := &Release{TagName: "v0.1.0", Assets: []Asset{{Name: client.ArchiveName("v0.1.0")}}}
	if _, _, err := client.FindAsset(release); err == nil {
		t.Fatal("accepted a release without checksums")
	}
	if err := client.Install(t.Context(), &release.Assets[0], nil, ""); err == nil {
		t.Fatal("tried installing without a checksum")
	}
	if _, err := ExtractBinaryFromTarGz(buildTestTarGz(t, "porthavn", nil), "porthavn"); err == nil {
		t.Fatal("accepted an empty executable")
	}
}
