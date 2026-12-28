package updater

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DefaultRepo is the GitHub repository used for release checks.
const DefaultRepo = "FelipeSrutkoske/PortHavn"

// ErrNoRelease allows the official CLI to fall back to its Go module on 404.
var ErrNoRelease = errors.New("nenhuma release encontrada")

// Release represents a GitHub release response (subset of fields).
type Release struct {
	TagName string  `json:"tag_name"`
	Name    string  `json:"name"`
	HTMLURL string  `json:"html_url"`
	Assets  []Asset `json:"assets"`
}

// Asset represents a single downloadable artifact in a release.
type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// Client checks for and installs PortHavn releases from GitHub.
type Client struct {
	APIBase    string // defaults to "https://api.github.com"
	HTTPClient *http.Client
	Repo       string
	OS         string
	Arch       string
	BinaryName string
}

// NewClient creates an updater Client with sensible defaults.
func NewClient(repo string) *Client {
	if strings.TrimSpace(repo) == "" {
		repo = DefaultRepo
	}
	return &Client{
		APIBase:    "https://api.github.com",
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
		Repo:       strings.Trim(repo, "/"),
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		BinaryName: "porthavn",
	}
}

// FetchRelease fetches the latest release (when tag == "") or a specific tag.
func (c *Client) FetchRelease(ctx context.Context, tag string) (*Release, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(c.APIBase, "/"), c.Repo)
	if tag != "" {
		if !strings.HasPrefix(tag, "v") {
			tag = "v" + tag
		}
		url = fmt.Sprintf("%s/repos/%s/releases/tags/%s", strings.TrimRight(c.APIBase, "/"), c.Repo, tag)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", c.BinaryName+"-updater")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("erro ao consultar releases de %s: %w", c.Repo, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%w em %s (verifique o repositório ou publique uma tag v*)", ErrNoRelease, c.Repo)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("GitHub API retornou %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var rel Release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("erro ao ler resposta da release: %w", err)
	}
	return &rel, nil
}

// ArchiveName returns the expected release archive filename for this OS/Arch.
func (c *Client) ArchiveName(tag string) string {
	ver := strings.TrimPrefix(tag, "v")
	return fmt.Sprintf("%s_%s_%s_%s.tar.gz", c.BinaryName, ver, c.OS, c.Arch)
}

// FindAsset locates the matching archive and required checksums asset.
func (c *Client) FindAsset(rel *Release) (archive *Asset, checksums *Asset, err error) {
	want := c.ArchiveName(rel.TagName)
	for i := range rel.Assets {
		a := &rel.Assets[i]
		if a.Name == want {
			archive = a
		}
		if a.Name == "checksums.txt" {
			checksums = a
		}
	}
	if archive == nil {
		return nil, checksums, fmt.Errorf("asset %s não encontrado na release %s (%s/%s)", want, rel.TagName, c.OS, c.Arch)
	}
	if checksums == nil {
		return nil, nil, errors.New("release sem checksums.txt. Atualização cancelada")
	}
	return archive, checksums, nil
}

// Install downloads the archive, verifies its SHA-256 checksum,
// extracts the binary, and atomically replaces destPath.
func (c *Client) Install(ctx context.Context, archive *Asset, checksums *Asset, destPath string) error {
	if checksums == nil {
		return errors.New("checksums.txt obrigatório para atualizar")
	}
	archiveData, err := c.download(ctx, archive.BrowserDownloadURL)
	if err != nil {
		return fmt.Errorf("falha ao baixar %s: %w", archive.Name, err)
	}

	csData, err := c.download(ctx, checksums.BrowserDownloadURL)
	if err != nil {
		return fmt.Errorf("falha ao baixar checksums.txt: %w", err)
	}
	if err := VerifyChecksum(archive.Name, archiveData, csData); err != nil {
		return err
	}

	binData, err := ExtractBinaryFromTarGz(archiveData, c.BinaryName)
	if err != nil {
		return err
	}

	return ReplaceExecutable(destPath, binData)
}

func (c *Client) download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.BinaryName+"-updater")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d ao baixar %s", resp.StatusCode, url)
	}
	// Safety cap: 100 MB.
	return io.ReadAll(io.LimitReader(resp.Body, 100*1024*1024))
}

// VerifyChecksum checks that SHA-256(data) matches the entry for filename in checksums.txt.
func VerifyChecksum(filename string, data []byte, checksumsTxt []byte) error {
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])

	scanner := bufio.NewScanner(bytes.NewReader(checksumsTxt))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[1], "*")
		if name == filename {
			if hash != got {
				return fmt.Errorf("checksum inválido para %s: esperado %s, recebido %s", filename, hash, got)
			}
			return nil
		}
	}
	return fmt.Errorf("checksum para %s não encontrado em checksums.txt", filename)
}

// ExtractBinaryFromTarGz extracts the named binary from a .tar.gz archive.
func ExtractBinaryFromTarGz(archive []byte, binaryName string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("erro ao descompactar tar.gz: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("erro ao ler archive tar: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if filepath.Base(hdr.Name) == binaryName {
			if hdr.Size <= 0 || hdr.Size > 100*1024*1024 {
				return nil, errors.New("tamanho inválido do executável no pacote")
			}
			return io.ReadAll(tr)
		}
	}
	return nil, fmt.Errorf("binário %q não encontrado dentro do archive", binaryName)
}

// ReplaceExecutable atomically writes newBinary over destPath.
func ReplaceExecutable(destPath string, newBinary []byte) error {
	dir := filepath.Dir(destPath)
	tmp, err := os.CreateTemp(dir, ".porthavn-update-*")
	if err != nil {
		return fmt.Errorf("sem permissão para atualizar em %s (tente sudo ou instale em ~/.local/bin): %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(newBinary); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return fmt.Errorf("falha ao substituir binário %s: %w", destPath, err)
	}
	cleanup = false
	return nil
}

// CompareVersions compares two semver-like strings (e.g. "0.1.0" vs "v0.2.0").
// Returns -1 if a < b, 0 if a == b, 1 if a > b.
func CompareVersions(a, b string) int {
	pa := parseSemverParts(a)
	pb := parseSemverParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func parseSemverParts(v string) [3]int {
	v = strings.TrimSpace(strings.TrimPrefix(v, "v"))
	if idx := strings.IndexAny(v, "-+"); idx != -1 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err == nil {
			out[i] = n
		}
	}
	return out
}
