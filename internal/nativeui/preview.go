package nativeui

import (
	"bytes"
	"context"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type filePreview struct {
	path, info, body string
	bitmap           *ui.Bitmap
}

func (c *Controller) previewSelected() {
	if c.tools.preview.Peek() != nil {
		c.stopPreview()
		return
	}
	if it, ok := c.selectedItem(); ok {
		c.startPreview(it.Path)
	}
}
func (c *Controller) startPreview(path string) {
	c.stopPreview()
	f := &c.tools
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	f.cancel = cancel
	seq := f.seq
	f.preview.Set(&filePreview{path: path, info: "…"})
	go func() {
		defer cancel()
		p := readPreview(ctx, path)
		c.Post(func() {
			if seq == f.seq {
				f.preview.Set(p)
			}
		})
	}()
}
func (c *Controller) buildPreview() {
	f := &c.tools
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(U12), s.Overflow(s.Clip)).Children(func() {
		c.actionButton("返回", c.stopPreview)
		ui.For(func() []*filePreview {
			if p := f.preview.Get(); p != nil {
				return []*filePreview{p}
			}
			return nil
		}, func(p *filePreview) *filePreview { return p }, func(p *filePreview) {
			ui.Text(p.path).Style(s.FontSize(FsBody), s.SingleLine(true))
			ui.Text(p.info).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary))
			if p.bitmap != nil {
				ui.Image(p.bitmap).Style(s.Width(s.Fill), s.Grow(1))
			} else {
				ui.Text(p.body).Style(s.FontSize(FsUI), s.Width(s.Fill))
			}
		})
	})
}
func readPreview(ctx context.Context, path string) *filePreview {
	p := &filePreview{path: path}
	if ctx.Err() != nil {
		return p
	}
	st, err := os.Stat(path)
	if err != nil {
		p.info = err.Error()
		return p
	}
	p.info = fmt.Sprintf("%d B · %s", st.Size(), st.ModTime().Format("2006-01-02 15:04"))
	if !st.IsDir() && !st.Mode().IsRegular() {
		return p
	}
	file, err := os.Open(path)
	if err != nil {
		p.body = err.Error()
		return p
	}
	defer file.Close()
	if st.IsDir() {
		names, e := file.Readdirnames(17)
		if e != nil && e != io.EOF {
			p.body = e.Error()
			return p
		}
		if len(names) > 16 {
			names[16] = "…"
		}
		p.body = strings.Join(names, "\n")
		return p
	}
	var data []byte
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".pdf", ".mp4", ".mov", ".avi", ".mkv", ".webm":
		data, err = renderPage(ctx, path, ext == ".pdf")
	case ".png", ".jpg", ".jpeg", ".gif":
		if st.Size() > 32<<20 {
			p.body = "> 32 MiB"
			return p
		}
		data, err = io.ReadAll(io.LimitReader(file, (32<<20)+1))
	default:
		data, err = io.ReadAll(io.LimitReader(file, 8193))
		if err != nil {
			p.body = err.Error()
			return p
		}
		if !bytes.Contains(data, []byte{0}) {
			p.body = strings.ToValidUTF8(string(data[:min(8192, len(data))]), "�")
			if len(data) > 8192 {
				p.body += "…"
			}
		}
		return p
	}
	if err != nil {
		p.body = err.Error()
		return p
	}
	if ctx.Err() != nil {
		return p
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		p.body = err.Error()
		return p
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 24000000/cfg.Height {
		p.body = "> 24 MP"
		return p
	}
	p.bitmap, err = ui.DecodeBitmapScaled(data, 900)
	if err != nil {
		p.body = err.Error()
	}
	return p
}
func renderPage(ctx context.Context, path string, pdf bool) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, os.ErrInvalid
	}
	name := "ffmpeg.exe"
	args := []string{"-nostdin", "-v", "error", "-protocol_whitelist", "file", "-format_whitelist", "mov,matroska,webm,avi", "-i", path, "-frames:v", "1", "-vf", "scale=640:-2", "-f", "image2pipe", "-vcodec", "png", "pipe:1"}
	if pdf {
		name = "pdftoppm.exe"
		args = []string{"-singlefile", "-f", "1", "-l", "1", "-scale-to", "900", "-png", path}
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	b, e := io.ReadAll(io.LimitReader(pipe, 8<<20))
	pipe.Close()
	err = cmd.Wait()
	if e != nil {
		return nil, e
	}
	return b, err
}
