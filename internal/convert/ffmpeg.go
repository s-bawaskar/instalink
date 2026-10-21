package convert

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func FFmpegPath(dataDir string) string {
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	p := filepath.Join(dataDir, "tools", "ffmpeg.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func runFFmpeg(dataDir string, args ...string) error {
	ff := FFmpegPath(dataDir)
	if ff == "" {
		return errors.New("FFmpeg is not installed — install it from the Devices tab")
	}
	var buf bytes.Buffer
	c := hide(exec.Command(ff, append([]string{"-y", "-hide_banner", "-loglevel", "error"}, args...)...))
	c.Stderr = &buf
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(buf.String())
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		return fmt.Errorf("ffmpeg failed: %s", msg)
	}
	return nil
}

const ffmpegURL = "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"

// InstallFFmpeg downloads a static FFmpeg build into <dataDir>\tools.
func InstallFFmpeg(dataDir string) error {
	resp, err := http.Get(ffmpegURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	tmp, err := os.CreateTemp("", "ffmpeg-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()

	zr, err := zip.OpenReader(tmp.Name())
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, "/bin/ffmpeg.exe") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		dir := filepath.Join(dataDir, "tools")
		os.MkdirAll(dir, 0o755)
		out, err := os.Create(filepath.Join(dir, "ffmpeg.exe"))
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, rc)
		return err
	}
	return errors.New("ffmpeg.exe not found in download")
}
