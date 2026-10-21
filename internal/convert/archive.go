package convert

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func zipFiles(in []string, out string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	used := map[string]bool{}
	for _, p := range in {
		name := filepath.Base(p)
		for n := 2; used[name]; n++ {
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), n, filepath.Ext(p))
		}
		used[name] = true
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		src, err := os.Open(p)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, src)
		src.Close()
		if err != nil {
			return err
		}
	}
	return zw.Close()
}

// unzipTo extracts into dir (created fresh) and returns the extracted file paths.
func unzipTo(zipPath, dir string) ([]string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	dir = UniquePath(filepath.Dir(dir), filepath.Base(dir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	var total int64
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		total += int64(zf.UncompressedSize64)
		if total > 8<<30 {
			return out, errors.New("archive too large")
		}
		dest := filepath.Join(dir, filepath.FromSlash(zf.Name))
		if rel, err := filepath.Rel(dir, dest); err != nil || strings.HasPrefix(rel, "..") { // zip-slip guard
			continue
		}
		os.MkdirAll(filepath.Dir(dest), 0o755)
		rc, err := zf.Open()
		if err != nil {
			return out, err
		}
		w, err := os.Create(dest)
		if err == nil {
			_, err = io.Copy(w, rc)
			w.Close()
		}
		rc.Close()
		if err != nil {
			return out, err
		}
		out = append(out, dest)
	}
	if len(out) == 0 {
		return nil, errors.New("archive is empty")
	}
	return out, nil
}
