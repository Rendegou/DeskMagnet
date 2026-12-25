package desktop

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

type bakeBuffers struct {
	distSq []float64
	dist   []float64
	f      []float64
	d      []float64
	v      []int
	z      []float64
}

var bakeBufPool = sync.Pool{
	New: func() any {
		const size = 256
		return &bakeBuffers{
			distSq: make([]float64, size*size),
			dist:   make([]float64, size*size),
			f:      make([]float64, size),
			d:      make([]float64, size),
			v:      make([]int, size),
			z:      make([]float64, size+1),
		}
	},
}

// IconService extracts native OS icons, pre-bakes DeskMagnet's 3D die-cut fridge-magnet
// sticker (white dilated contour + 3D rubber bevel + soft drop shadow) ONCE in Go,
// caches the result in RAM and disk, and serves icons over a local HTTP/1.1 keep-alive
// server so WebView2 fetches icons in parallel with zero UI-thread stutter and 120fps DOM blits.
type IconService struct {
	cacheDir string
	baseURL  string
	token    string
	listener net.Listener

	mu       sync.RWMutex
	idToPath map[string]string
	mem      map[string][]byte

	flightMu sync.Mutex
	inFlight map[string]*iconCall

	// Limits concurrent shell icon calls so the Windows UI thread stays silky smooth.
	extractSem chan struct{}
}

type iconCall struct {
	done chan struct{}
	data []byte
	err  error
}

// NewIconService creates a cached icon provider backed by cacheDir and starts a
// lightweight local HTTP/1.1 server for parallel WebView2 icon fetching.
func NewIconService(cacheDir string) *IconService {
	v4Dir := filepath.Join(cacheDir, "v4")
	_ = os.MkdirAll(v4Dir, 0o755)

	var tokBytes [12]byte
	_, _ = rand.Read(tokBytes[:])
	token := hex.EncodeToString(tokBytes[:])

	s := &IconService{
		cacheDir:   v4Dir,
		token:      token,
		idToPath:   map[string]string{},
		mem:        map[string][]byte{},
		inFlight:   map[string]*iconCall{},
		extractSem: make(chan struct{}, 2),
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		s.listener = ln
		s.baseURL = "http://" + ln.Addr().String() + "/" + token
		srv := &http.Server{
			Handler:           s,
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() { _ = srv.Serve(ln) }()
	}
	return s
}

// NewNativeIconService creates a disk-cached icon provider with no HTTP listener,
// for in-process GPU-native UI rendering (zero local TCP port or HTTP overhead).
func NewNativeIconService(cacheDir string) *IconService {
	v4Dir := filepath.Join(cacheDir, "v4")
	_ = os.MkdirAll(v4Dir, 0o755)
	return &IconService{
		cacheDir:   v4Dir,
		idToPath:   map[string]string{},
		mem:        map[string][]byte{},
		inFlight:   map[string]*iconCall{},
		extractSem: make(chan struct{}, 2),
	}
}

// GetIconPNG returns the cached or freshly baked 256px PNG bytes for path directly in Go.
func (s *IconService) GetIconPNG(ctx context.Context, path, ver, style, theme string) ([]byte, error) {
	if style != "native" {
		style = "magnet"
	}
	if theme != "dark" {
		theme = "light"
	}
	return s.getIcon(ctx, path, ver, style, theme)
}

// BaseURL returns the local parallel HTTP icon base URL (e.g. "http://127.0.0.1:54321/<token>").
func (s *IconService) BaseURL() string {
	return s.baseURL
}

// Close shuts down the local icon listener cleanly on app exit.
func (s *IconService) Close() {
	if s.listener != nil {
		_ = s.listener.Close()
	}
}

// UpdatePaths refreshes the allowed ID -> filesystem path map after a desktop scan.
func (s *IconService) UpdatePaths(mapping map[string]string) {
	s.mu.Lock()
	s.idToPath = mapping
	s.mu.Unlock()
}

// ServeHTTP handles `/<token>/item?id=<id>&v=<modTime>&style=magnet|native&theme=light|dark`.
func (s *IconService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	expectedPrefix := "/" + s.token + "/item"
	if r.URL.Path != expectedPrefix && r.URL.Path != "/item" {
		http.NotFound(w, r)
		return
	}

	id := r.URL.Query().Get("id")
	ver := r.URL.Query().Get("v")
	style := r.URL.Query().Get("style")
	if style != "native" {
		style = "magnet"
	}
	theme := r.URL.Query().Get("theme")
	if theme != "dark" {
		theme = "light"
	}
	if id == "" {
		http.NotFound(w, r)
		return
	}

	s.mu.RLock()
	path := s.idToPath[id]
	s.mu.RUnlock()
	if path == "" {
		http.NotFound(w, r)
		return
	}

	data, err := s.getIcon(r.Context(), path, ver, style, theme)
	if err != nil || len(data) == 0 {
		if r.Context().Err() != nil {
			return
		}
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *IconService) getIcon(ctx context.Context, path, ver, style, theme string) ([]byte, error) {
	cacheKey := iconCacheKey(path, ver, style, theme)

	// 1. Hot RAM cache (0.001ms)
	s.mu.RLock()
	if data, ok := s.mem[cacheKey]; ok {
		s.mu.RUnlock()
		return data, nil
	}
	s.mu.RUnlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 2. Singleflight dedup
	s.flightMu.Lock()
	if call, ok := s.inFlight[cacheKey]; ok {
		s.flightMu.Unlock()
		select {
		case <-call.done:
			return call.data, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &iconCall{done: make(chan struct{})}
	s.inFlight[cacheKey] = call
	s.flightMu.Unlock()

	defer func() {
		close(call.done)
		s.flightMu.Lock()
		delete(s.inFlight, cacheKey)
		s.flightMu.Unlock()
	}()

	// 3. Persistent disk cache (~0.2ms)
	diskPath := filepath.Join(s.cacheDir, cacheKey+".png")
	if data, err := os.ReadFile(diskPath); err == nil && len(data) > 0 {
		s.storeMem(cacheKey, data)
		call.data = data
		return data, nil
	}

	// 4. Extract raw native icon (256px crisp HiDPI) with cancellable semaphore wait
	rawKey := iconCacheKey(path, ver, "native", "light")
	rawPNG, err := s.getRawNativePNG(ctx, rawKey, path)
	if err != nil || len(rawPNG) == 0 {
		call.err = err
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		call.err = err
		return nil, err
	}

	var out []byte
	if style == "native" {
		out = rawPNG
	} else {
		baked, bErr := BakeMagnetStickerPNG(rawPNG, theme == "dark")
		if bErr != nil || len(baked) == 0 {
			out = rawPNG
		} else {
			out = baked
		}
	}

	s.storeMem(cacheKey, out)
	_ = os.WriteFile(diskPath, out, 0o644)
	call.data = out
	return out, nil
}

func (s *IconService) getRawNativePNG(ctx context.Context, rawKey, path string) ([]byte, error) {
	s.mu.RLock()
	if data, ok := s.mem[rawKey]; ok {
		s.mu.RUnlock()
		return data, nil
	}
	s.mu.RUnlock()

	rawDisk := filepath.Join(s.cacheDir, rawKey+".png")
	if data, err := os.ReadFile(rawDisk); err == nil && len(data) > 0 {
		s.storeMem(rawKey, data)
		return data, nil
	}

	select {
	case s.extractSem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	data, err := mygo.Shell.FileIcon(path, 256)
	if err != nil || len(data) == 0 {
		if ext := filepath.Ext(path); ext != "" {
			data, err = mygo.Shell.TypeIcon(ext, 256)
		}
	}
	if err != nil || len(data) == 0 {
		data, err = mygo.Shell.TypeIcon(".exe", 256)
	}
	<-s.extractSem

	if err != nil || len(data) == 0 {
		return nil, fmt.Errorf("extract icon %s: %w", path, err)
	}

	s.storeMem(rawKey, data)
	_ = os.WriteFile(rawDisk, data, 0o644)
	return data, nil
}

// Prewarm gently warms up icons in the background so searching top-level apps hits RAM cache instantly.
// Prewarm ensures missing icons are extracted & baked to disk without bloating RAM.
// Icons already cached on disk are skipped in <0.01ms (served straight from OS page cache).
func (s *IconService) Prewarm(items []DesktopItem, style, theme string, limit int) {
	if style != "native" {
		style = "magnet"
	}
	if theme != "dark" {
		theme = "light"
	}
	n := len(items)
	if limit > 0 && limit < n {
		n = limit
	}
	ctx := context.Background()
	bakedAny := false
	for i := range n {
		it := items[i]
		if !it.UseNativeIcon {
			continue
		}
		ver := strconv.FormatInt(it.ModTime, 10)
		cacheKey := iconCacheKey(it.Path, ver, style, theme)
		diskPath := filepath.Join(s.cacheDir, cacheKey+".png")
		if info, err := os.Stat(diskPath); err == nil && info.Size() > 0 {
			continue
		}
		bakedAny = true
		_, _ = s.getIcon(ctx, it.Path, ver, style, theme)
		if i < 20 {
			time.Sleep(4 * time.Millisecond)
		} else {
			time.Sleep(18 * time.Millisecond)
		}
	}
	if bakedAny {
		s.ClearMemCache()
		debug.FreeOSMemory()
		TrimProcessMemory()
	}
}

// ClearMemCache drops RAM-cached icon bytes (disk cache remains instant via OS page cache).
func (s *IconService) ClearMemCache() {
	s.mu.Lock()
	clear(s.mem)
	s.mu.Unlock()
}

func (s *IconService) storeMem(key string, data []byte) {
	s.mu.Lock()
	if len(s.mem) >= 24 {
		for k := range s.mem {
			delete(s.mem, k)
			if len(s.mem) < 16 {
				break
			}
		}
	}
	s.mem[key] = data
	s.mu.Unlock()
}

func iconCacheKey(path, ver, style, theme string) string {
	t := theme
	if style == "native" {
		t = "any"
	}
	sum := sha1.Sum([]byte(path + "|" + ver + "|" + style + "|" + t))
	return hex.EncodeToString(sum[:12])
}

// BakeMagnetStickerPNG transforms any alpha-transparent icon PNG into a pre-rendered
// 256x256 HiDPI DeskMagnet 3D die-cut fridge-magnet sticker (anti-aliased white thick contour
// + 3D soft-rubber bevel thickness + soft ambient drop shadow).
// Uses an O(W*H) exact separable Euclidean Distance Transform.
func BakeMagnetStickerPNG(rawPNG []byte, darkTheme bool) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(rawPNG))
	if err != nil {
		return nil, err
	}

	const (
		canvasSize = 256
		iconBox    = 176
		padX       = (canvasSize - iconBox) / 2 // 40
		padY       = 28                         // leave extra room at bottom for 3D bevel + shadow
		dilateR    = 12.8                       // smooth white die-cut sticker thickness
		bevelDY    = 10                         // 3D soft-rubber bevel offset
		shadowDY   = 20                         // soft drop shadow offset
		shadowBlur = 13.0                       // smooth shadow feathering radius
	)

	// 1. Scale/center source icon into 256x256 NRGBA buffer.
	// If Windows IShellItemImageFactory returned a legacy small icon boxed inside a hollow
	// 256x256 Explorer frame, strip the outer frame so the actual icon fills the magnet cleanly.
	src = stripWindowsSmallIconFrame(src)
	iconLayer := image.NewNRGBA(image.Rect(0, 0, canvasSize, canvasSize))
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return rawPNG, nil
	}

	// Trim excessive outer transparent padding if icon already has margins, while preserving aspect ratio
	fitScale := min(float64(iconBox)/float64(sw), float64(iconBox)/float64(sh))
	dw := max(1, int(math.Round(float64(sw)*fitScale)))
	dh := max(1, int(math.Round(float64(sh)*fitScale)))
	offX := (canvasSize - dw) / 2
	offY := padY + (iconBox-dh)/2

	bilinearBlit(iconLayer, src, offX, offY, dw, dh)

	// 2. Compute exact squared Euclidean distance from opaque icon silhouette (alpha >= 28)
	// Reuse pooled 256x256 buffers to avoid 1MB+ heap churn per icon bake.
	bufs := bakeBufPool.Get().(*bakeBuffers)
	defer bakeBufPool.Put(bufs)

	const inf = 1e9
	distSq := bufs.distSq
	for y := range canvasSize {
		rowOff := y * canvasSize
		for x := range canvasSize {
			a := iconLayer.Pix[y*iconLayer.Stride+x*4+3]
			if a >= 28 {
				distSq[rowOff+x] = 0
			} else {
				distSq[rowOff+x] = inf
			}
		}
	}
	edt2DPooled(distSq, canvasSize, canvasSize, bufs)

	// Precompute exact distance (sqrt) for sticker + shadow masks
	dist := bufs.dist
	for i, d2 := range distSq {
		dist[i] = math.Sqrt(d2)
	}

	// 3. Composite final sticker: Soft Drop Shadow -> 3D Bevel -> Pure White Sticker -> Crisp Icon
	out := image.NewNRGBA(image.Rect(0, 0, canvasSize, canvasSize))

	bevelCol := color.NRGBA{R: 0xCD, G: 0xD4, B: 0xDF, A: 0xFF}
	shadowMaxAlpha := 0.19
	if darkTheme {
		bevelCol = color.NRGBA{R: 0x2B, G: 0x30, B: 0x3A, A: 0xFF}
		shadowMaxAlpha = 0.34
	}

	for y := range canvasSize {
		for x := range canvasSize {
			var rAcc, gAcc, bAcc, aAcc float64

			// Layer 1: Soft physical drop shadow (sampled from y - shadowDY)
			if sy := y - shadowDY; sy >= 0 {
				sd := dist[sy*canvasSize+x] - dilateR
				if sd < shadowBlur {
					var sa float64
					if sd <= 0 {
						sa = shadowMaxAlpha
					} else {
						t := 1.0 - sd/shadowBlur
						sa = shadowMaxAlpha * t * t
					}
					rAcc, gAcc, bAcc, aAcc = overRGBA(rAcc, gAcc, bAcc, aAcc, 16, 20, 28, sa)
				}
			}

			// Layer 2: 3D soft-rubber bevel thickness (sampled from y - bevelDY)
			if by := y - bevelDY; by >= 0 {
				ba := clamp01(dilateR + 0.5 - dist[by*canvasSize+x])
				if ba > 0 {
					rAcc, gAcc, bAcc, aAcc = overRGBA(
						rAcc, gAcc, bAcc, aAcc,
						float64(bevelCol.R), float64(bevelCol.G), float64(bevelCol.B), ba,
					)
				}
			}

			// Layer 3: Pure white die-cut sticker border
			wa := clamp01(dilateR + 0.5 - dist[y*canvasSize+x])
			if wa > 0 {
				rAcc, gAcc, bAcc, aAcc = overRGBA(rAcc, gAcc, bAcc, aAcc, 255, 255, 255, wa)
			}

			// Layer 4: Original crisp native icon
			iOff := y*iconLayer.Stride + x*4
			if ia := float64(iconLayer.Pix[iOff+3]) / 255.0; ia > 0 {
				rAcc, gAcc, bAcc, aAcc = overRGBA(
					rAcc, gAcc, bAcc, aAcc,
					float64(iconLayer.Pix[iOff]),
					float64(iconLayer.Pix[iOff+1]),
					float64(iconLayer.Pix[iOff+2]),
					ia,
				)
			}

			if aAcc > 0.001 {
				oOff := y*out.Stride + x*4
				out.Pix[oOff] = uint8(clamp255(rAcc / aAcc))
				out.Pix[oOff+1] = uint8(clamp255(gAcc / aAcc))
				out.Pix[oOff+2] = uint8(clamp255(bAcc / aAcc))
				out.Pix[oOff+3] = uint8(clamp255(aAcc * 255.0))
			}
		}
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// stripWindowsSmallIconFrame detects the Windows Explorer 256px boxed-small-icon frame
// (1-4px faint border at the outer edge, wide empty transparent moat from ~5%-20% inward,
// and a small legacy 32-64px icon centered inside) and crops cleanly to the inner icon.
func stripWindowsSmallIconFrame(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 128 || h < 128 {
		return src
	}

	outer := max(6, w/24) // skip the 1-4px Explorer hairline border
	inner := w / 5        // 20% inward moat boundary
	if inner <= outer+4 || inner*2 >= w || inner*2 >= h {
		return src
	}

	// Verify the moat ring (between outer and inner from all 4 sides) is completely empty.
	for y := outer; y < h-outer; y++ {
		for x := outer; x < w-outer; x++ {
			inMoat := x < inner || x >= w-inner || y < inner || y >= h-inner
			if !inMoat {
				continue
			}
			_, _, _, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			if a>>8 >= 16 {
				return src
			}
		}
	}

	// Find tight bounding box of the centered inner icon inside [inner..w-inner).
	minX, minY := w, h
	maxX, maxY := -1, -1
	for y := inner; y < h-inner; y++ {
		for x := inner; x < w-inner; x++ {
			_, _, _, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			if a>>8 >= 16 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return src
	}

	cw, ch := maxX-minX+1, maxY-minY+1
	if cw < 16 || ch < 16 {
		return src
	}

	// Keep square aspect around the cropped inner icon with 2px breathing room.
	side := max(cw, ch) + 4
	cx := (minX + maxX) / 2
	cy := (minY + maxY) / 2
	x0 := max(outer, cx-side/2)
	y0 := max(outer, cy-side/2)
	x1 := min(w-outer, x0+side)
	y1 := min(h-outer, y0+side)

	cropped := image.NewNRGBA(image.Rect(0, 0, x1-x0, y1-y0))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			cropped.Set(x-x0, y-y0, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return cropped
}

// overRGBA performs standard Porter-Duff source-over compositing in premultiplied RGB space.
func overRGBA(dr, dg, db, da, sr, sg, sb, sa float64) (float64, float64, float64, float64) {
	inv := 1.0 - sa
	return sr*sa + dr*inv, sg*sa + dg*inv, sb*sa + db*inv, sa + da*inv
}

func clamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func clamp255(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return math.Round(v)
}

// bilinearBlit resizes src into dst at (offX, offY, dw, dh) with clean bilinear filtering.
func bilinearBlit(dst *image.NRGBA, src image.Image, offX, offY, dw, dh int) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	// Materialize source into NRGBA once for fast direct slice access
	srcN, ok := src.(*image.NRGBA)
	if !ok {
		srcN = image.NewNRGBA(image.Rect(0, 0, sw, sh))
		for y := range sh {
			for x := range sw {
				r, g, b, a := src.At(sb.Min.X+x, sb.Min.Y+y).RGBA()
				var nr, ng, nb uint8
				if a > 0 {
					nr = uint8((r * 0xFFFF / a) >> 8)
					ng = uint8((g * 0xFFFF / a) >> 8)
					nb = uint8((b * 0xFFFF / a) >> 8)
				}
				o := y*srcN.Stride + x*4
				srcN.Pix[o] = nr
				srcN.Pix[o+1] = ng
				srcN.Pix[o+2] = nb
				srcN.Pix[o+3] = uint8(a >> 8)
			}
		}
	}

	scaleX := float64(sw) / float64(dw)
	scaleY := float64(sh) / float64(dh)

	for y := range dh {
		sy := (float64(y)+0.5)*scaleY - 0.5
		y0 := max(0, min(sh-1, int(math.Floor(sy))))
		y1 := min(sh-1, y0+1)
		wy := sy - float64(y0)
		if wy < 0 {
			wy = 0
		}

		for x := range dw {
			sx := (float64(x)+0.5)*scaleX - 0.5
			x0 := max(0, min(sw-1, int(math.Floor(sx))))
			x1 := min(sw-1, x0+1)
			wx := sx - float64(x0)
			if wx < 0 {
				wx = 0
			}

			i00 := y0*srcN.Stride + x0*4
			i10 := y0*srcN.Stride + x1*4
			i01 := y1*srcN.Stride + x0*4
			i11 := y1*srcN.Stride + x1*4

			w00 := (1 - wx) * (1 - wy)
			w10 := wx * (1 - wy)
			w01 := (1 - wx) * wy
			w11 := wx * wy

			a00 := float64(srcN.Pix[i00+3])
			a10 := float64(srcN.Pix[i10+3])
			a01 := float64(srcN.Pix[i01+3])
			a11 := float64(srcN.Pix[i11+3])

			a := a00*w00 + a10*w10 + a01*w01 + a11*w11
			if a < 0.5 {
				continue
			}

			// Premultiplied interpolation avoids dark fringes around transparent icon edges
			r := (float64(srcN.Pix[i00])*a00*w00 + float64(srcN.Pix[i10])*a10*w10 + float64(srcN.Pix[i01])*a01*w01 + float64(srcN.Pix[i11])*a11*w11) / a
			g := (float64(srcN.Pix[i00+1])*a00*w00 + float64(srcN.Pix[i10+1])*a10*w10 + float64(srcN.Pix[i01+1])*a01*w01 + float64(srcN.Pix[i11+1])*a11*w11) / a
			b := (float64(srcN.Pix[i00+2])*a00*w00 + float64(srcN.Pix[i10+2])*a10*w10 + float64(srcN.Pix[i01+2])*a01*w01 + float64(srcN.Pix[i11+2])*a11*w11) / a

			o := (offY+y)*dst.Stride + (offX+x)*4
			dst.Pix[o] = uint8(clamp255(r))
			dst.Pix[o+1] = uint8(clamp255(g))
			dst.Pix[o+2] = uint8(clamp255(b))
			dst.Pix[o+3] = uint8(clamp255(a))
		}
	}
}

// edt2DPooled computes the exact 2D squared Euclidean Distance Transform in O(W*H) time
// reusing pooled scratch slices (zero heap allocation per icon).
func edt2DPooled(grid []float64, w, h int, bufs *bakeBuffers) {
	f := bufs.f
	d := bufs.d
	v := bufs.v
	z := bufs.z

	// Pass 1: columns
	for x := range w {
		for y := range h {
			f[y] = grid[y*w+x]
		}
		edt1D(f[:h], d[:h], v[:h], z[:h+1])
		for y := range h {
			grid[y*w+x] = d[y]
		}
	}
	// Pass 2: rows
	for y := range h {
		row := y * w
		copy(f[:w], grid[row:row+w])
		edt1D(f[:w], d[:w], v[:w], z[:w+1])
		copy(grid[row:row+w], d[:w])
	}
}

func edt1D(f, d []float64, v []int, z []float64) {
	n := len(f)
	k := 0
	v[0] = 0
	z[0] = math.Inf(-1)
	z[1] = math.Inf(1)

	for q := 1; q < n; q++ {
		var s float64
		for {
			r := v[k]
			s = ((f[q] + float64(q*q)) - (f[r] + float64(r*r))) / float64(2*(q-r))
			if s <= z[k] {
				k--
				if k < 0 {
					k = 0
					break
				}
			} else {
				break
			}
		}
		k++
		v[k] = q
		z[k] = s
		z[k+1] = math.Inf(1)
	}

	k = 0
	for q := range n {
		for z[k+1] < float64(q) {
			k++
		}
		r := v[k]
		dq := float64(q - r)
		d[q] = dq*dq + f[r]
	}
}
