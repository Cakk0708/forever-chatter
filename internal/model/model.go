package model

import (
	"archive/tar"
	"compress/bzip2"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultModelName = "sherpa-onnx-sense-voice-zh-en-ja-ko-yue-2024-07-17"
	DefaultModelURL  = "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/" + DefaultModelName + ".tar.bz2"
)

type Paths struct {
	Dir    string
	Model  string
	Tokens string
}

// Resolve locates an installed SenseVoice model.
// It checks next to the executable first (portable bundle), then the user config dir.
func Resolve(modelsDir string) Paths {
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "models", DefaultModelName),
			filepath.Join(exeDir, "..", "Resources", "models", DefaultModelName),
		)
	}
	if modelsDir != "" {
		candidates = append(candidates, filepath.Join(modelsDir, DefaultModelName))
	}

	for _, dir := range candidates {
		p := makePaths(dir)
		if p.IsReady() {
			return p
		}
	}
	return makePaths(filepath.Join(modelsDir, DefaultModelName))
}

func makePaths(dir string) Paths {
	return Paths{
		Dir:    dir,
		Model:  filepath.Join(dir, "model.int8.onnx"),
		Tokens: filepath.Join(dir, "tokens.txt"),
	}
}

func (p Paths) IsReady() bool {
	if p.Model == "" || p.Tokens == "" {
		return false
	}
	if info, err := os.Stat(p.Model); err != nil || info.Size() == 0 {
		return false
	}
	if info, err := os.Stat(p.Tokens); err != nil || info.Size() == 0 {
		return false
	}
	return true
}

// EnsureDownloaded downloads and extracts the quantized SenseVoice model (~150MB)
// directly in pure Go so players never have to run any shell script.
func EnsureDownloaded(ctx context.Context, modelsDir string, onProgress func(percent int, msg string)) (Paths, error) {
	existing := Resolve(modelsDir)
	if existing.IsReady() {
		return existing, nil
	}
	if err := os.MkdirAll(modelsDir, 0o755); err != nil {
		return Paths{}, fmt.Errorf("create models dir: %w", err)
	}

	report := func(pct int, msg string) {
		if onProgress != nil {
			onProgress(pct, msg)
		}
	}

	report(0, "正在连接下载 SenseVoice 离线语音模型…")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, DefaultModelURL, nil)
	if err != nil {
		return Paths{}, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Paths{}, fmt.Errorf("download model: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Paths{}, fmt.Errorf("download model HTTP %d", resp.StatusCode)
	}

	tmpArchive := filepath.Join(modelsDir, DefaultModelName+".tar.bz2.part")
	outFile, err := os.Create(tmpArchive)
	if err != nil {
		return Paths{}, err
	}

	total := resp.ContentLength
	var written int64
	buf := make([]byte, 64*1024)
	lastPct := -1
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := outFile.Write(buf[:n]); werr != nil {
				outFile.Close()
				_ = os.Remove(tmpArchive)
				return Paths{}, werr
			}
			written += int64(n)
			if total > 0 {
				pct := int(written * 90 / total)
				if pct != lastPct {
					lastPct = pct
					report(pct, fmt.Sprintf("正在下载离线模型 %d%% (%.1f/%.1f MB)…", pct, float64(written)/1e6, float64(total)/1e6))
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			outFile.Close()
			_ = os.Remove(tmpArchive)
			return Paths{}, rerr
		}
	}
	if err := outFile.Close(); err != nil {
		_ = os.Remove(tmpArchive)
		return Paths{}, err
	}
	defer os.Remove(tmpArchive)

	report(92, "正在解压离线语音模型…")
	if err := extractTarBz2(tmpArchive, modelsDir); err != nil {
		return Paths{}, fmt.Errorf("extract model: %w", err)
	}

	finalPaths := makePaths(filepath.Join(modelsDir, DefaultModelName))
	if !finalPaths.IsReady() {
		return Paths{}, fmt.Errorf("extracted model incomplete at %s", finalPaths.Dir)
	}
	report(100, "SenseVoice 离线语音模型已就绪")
	return finalPaths, nil
}

func extractTarBz2(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	tr := tar.NewReader(bzip2.NewReader(f))
	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		target := filepath.Join(destDir, hdr.Name)
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) && filepath.Clean(target) != filepath.Clean(destDir) {
			return fmt.Errorf("illegal archive path: %s", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			// Only keep model.int8.onnx and tokens.txt to save ~600MB of fp32 weights
			base := filepath.Base(target)
			if base != "model.int8.onnx" && base != "tokens.txt" {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		}
	}
	return nil
}
