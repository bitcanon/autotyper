package cli

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"math"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// FrameStyle is the window decoration drawn around a GIF.
type FrameStyle string

const (
	FrameNone    FrameStyle = "none"
	FrameMacOS   FrameStyle = "macos"
	FrameGnome   FrameStyle = "gnome"
	FrameWindows FrameStyle = "windows"
)

// ParseFrameStyle validates a --frame flag value.
func ParseFrameStyle(s string) (FrameStyle, error) {
	switch FrameStyle(s) {
	case FrameNone, FrameMacOS, FrameGnome, FrameWindows:
		return FrameStyle(s), nil
	}
	return "", fmt.Errorf("unknown frame %q: use none, macos, gnome or windows", s)
}

const (
	frameMargin = 20
	frameBarH   = 38
)

type frameTheme struct {
	radius int
	bar    color.RGBA
	title  color.RGBA
}

var frameThemes = map[FrameStyle]frameTheme{
	FrameMacOS:   {10, color.RGBA{0x3a, 0x3a, 0x3c, 255}, color.RGBA{0xb4, 0xb4, 0xb8, 255}},
	FrameGnome:   {12, color.RGBA{0x30, 0x30, 0x34, 255}, color.RGBA{0xf0, 0xf0, 0xf0, 255}},
	FrameWindows: {8, color.RGBA{0x20, 0x20, 0x20, 255}, color.RGBA{0xe0, 0xe0, 0xe0, 255}},
}

// ApplyWindowFrame rewrites the GIF at path so that its frames are shown
// inside a window of the given style. The area around the window is transparent.
func ApplyWindowFrame(path string, style FrameStyle, title string) error {
	return ApplyWindowFrameWithTitleSize(path, style, title, 0)
}

// ValidateTitleFontSize accepts 0 for the style default or a size from 1 to 28 pixels.
func ValidateTitleFontSize(size int) error {
	if size < 0 || size > 28 {
		return fmt.Errorf("title font size must be between 1 and 28 pixels, or 0 for the default")
	}
	return nil
}

// ApplyWindowFrameWithTitleSize applies a window frame with the given title font
// size in pixels. A size of 0 uses the style's default.
func ApplyWindowFrameWithTitleSize(path string, style FrameStyle, title string, size int) error {
	if err := ValidateTitleFontSize(size); err != nil {
		return err
	}
	if style == FrameNone {
		return nil
	}
	theme := frameThemes[style]

	face, err := titleFace(style, size)
	if err != nil {
		return fmt.Errorf("create window title font: %w", err)
	}
	defer face.Close()
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	src, err := gif.DecodeAll(f)
	f.Close()
	if err != nil {
		return err
	}
	if len(src.Image) == 0 {
		return fmt.Errorf("%s contains no frames", path)
	}

	cw, ch := src.Config.Width, src.Config.Height
	W, H := cw+2*frameMargin, ch+frameBarH+2*frameMargin
	winRect := image.Rect(frameMargin, frameMargin, frameMargin+cw, frameMargin+frameBarH+ch)
	contentOrigin := image.Pt(frameMargin, frameMargin+frameBarH)

	// Chrome is drawn once as truecolor, then mapped to the shared palette
	chrome := image.NewRGBA(image.Rect(0, 0, W, H))
	inside := func(x, y int) bool { return inRoundedRect(x, y, winRect, theme.radius) }
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			if inside(x, y) {
				chrome.SetRGBA(x, y, theme.bar)
			}
		}
	}
	drawTitlebar(chrome, style, theme, winRect, title, face)

	// Shared palette: index 0 is transparent, then chrome, then content colors
	pal := color.Palette{color.RGBA{}}
	seen := map[color.RGBA]bool{}
	add := func(c color.Color) {
		r, g, b, a := c.RGBA()
		if a == 0 || len(pal) >= 256 {
			return
		}
		rgba := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
		if !seen[rgba] {
			seen[rgba] = true
			pal = append(pal, rgba)
		}
	}
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			if c := chrome.RGBAAt(x, y); c.A != 0 {
				add(c)
			}
		}
	}
	if src.Config.ColorModel != nil {
		if p, ok := src.Config.ColorModel.(color.Palette); ok {
			for _, c := range p {
				add(c)
			}
		}
	}
	for _, im := range src.Image {
		for _, c := range im.Palette {
			add(c)
		}
	}

	cache := map[color.RGBA]uint8{}
	nearest := func(c color.RGBA) uint8 {
		if i, ok := cache[c]; ok {
			return i
		}
		best, bestD := 1, int(^uint(0)>>1)
		for i := 1; i < len(pal); i++ {
			p := pal[i].(color.RGBA)
			dr, dg, db := int(p.R)-int(c.R), int(p.G)-int(c.G), int(p.B)-int(c.B)
			if d := dr*dr + dg*dg + db*db; d < bestD {
				best, bestD = i, d
			}
		}
		cache[c] = uint8(best)
		return uint8(best)
	}

	base := image.NewPaletted(image.Rect(0, 0, W, H), pal)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			if c := chrome.RGBAAt(x, y); c.A != 0 {
				base.SetColorIndex(x, y, nearest(c))
			}
		}
	}

	// Composite the source frames onto a canvas, honouring disposal methods
	canvas := image.NewRGBA(image.Rect(0, 0, cw, ch))
	first := src.Image[0].Palette[0]
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(first), image.Point{}, draw.Src)

	out := &gif.GIF{LoopCount: src.LoopCount, Config: image.Config{ColorModel: pal, Width: W, Height: H}}
	var prev *image.Paletted
	for i, fr := range src.Image {
		var saved *image.RGBA
		if i < len(src.Disposal) && src.Disposal[i] == gif.DisposalPrevious {
			saved = image.NewRGBA(canvas.Bounds())
			copy(saved.Pix, canvas.Pix)
		}
		draw.Draw(canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)

		cur := image.NewPaletted(base.Rect, pal)
		copy(cur.Pix, base.Pix)
		for y := 0; y < ch; y++ {
			for x := 0; x < cw; x++ {
				dx, dy := x+contentOrigin.X, y+contentOrigin.Y
				if !inside(dx, dy) {
					continue
				}
				c := canvas.RGBAAt(x, y)
				c.A = 255
				cur.SetColorIndex(dx, dy, nearest(c))
			}
		}

		delay := src.Delay[i]
		if prev == nil {
			out.Image = append(out.Image, cur)
			out.Delay = append(out.Delay, delay)
			out.Disposal = append(out.Disposal, gif.DisposalNone)
		} else if box := diffBounds(prev, cur); box.Empty() {
			out.Delay[len(out.Delay)-1] += delay
		} else {
			part := image.NewPaletted(box, pal)
			for y := box.Min.Y; y < box.Max.Y; y++ {
				for x := box.Min.X; x < box.Max.X; x++ {
					part.SetColorIndex(x, y, cur.ColorIndexAt(x, y))
				}
			}
			out.Image = append(out.Image, part)
			out.Delay = append(out.Delay, delay)
			out.Disposal = append(out.Disposal, gif.DisposalNone)
		}
		prev = cur

		if i < len(src.Disposal) {
			switch src.Disposal[i] {
			case gif.DisposalBackground:
				draw.Draw(canvas, fr.Bounds(), image.NewUniform(first), image.Point{}, draw.Src)
			case gif.DisposalPrevious:
				copy(canvas.Pix, saved.Pix)
			}
		}
	}

	w, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := gif.EncodeAll(w, out); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

func diffBounds(a, b *image.Paletted) image.Rectangle {
	box := image.Rectangle{}
	r := a.Rect
	for y := r.Min.Y; y < r.Max.Y; y++ {
		ra := a.Pix[(y-r.Min.Y)*a.Stride : (y-r.Min.Y)*a.Stride+r.Dx()]
		rb := b.Pix[(y-r.Min.Y)*b.Stride : (y-r.Min.Y)*b.Stride+r.Dx()]
		for x := range ra {
			if ra[x] != rb[x] {
				box = box.Union(image.Rect(x+r.Min.X, y, x+r.Min.X+1, y+1))
			}
		}
	}
	return box
}

func inRoundedRect(x, y int, r image.Rectangle, rad int) bool {
	if x < r.Min.X || x >= r.Max.X || y < r.Min.Y || y >= r.Max.Y {
		return false
	}
	cx, cy := x, y
	switch {
	case x < r.Min.X+rad:
		cx = r.Min.X + rad
	case x >= r.Max.X-rad:
		cx = r.Max.X - rad - 1
	}
	switch {
	case y < r.Min.Y+rad:
		cy = r.Min.Y + rad
	case y >= r.Max.Y-rad:
		cy = r.Max.Y - rad - 1
	}
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= rad*rad
}

func fillCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			if (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

func fillSmoothCircle(img *image.RGBA, cx, cy int, radius float64, c, background color.RGBA) {
	const samples = 8
	const levels = 4
	r := int(math.Ceil(radius))
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			covered := 0
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					dx := (x-cx)*2*samples + 2*sx + 1 - samples
					dy := (y-cy)*2*samples + 2*sy + 1 - samples
					if float64(dx*dx+dy*dy) <= 4*samples*samples*radius*radius {
						covered++
					}
				}
			}
			level := (covered*levels + samples*samples/2) / (samples * samples)
			if level == 0 {
				continue
			}
			blend := func(fg, bg uint8) uint8 {
				return uint8((int(fg)*level + int(bg)*(levels-level) + levels/2) / levels)
			}
			img.SetRGBA(x, y, color.RGBA{
				blend(c.R, background.R), blend(c.G, background.G), blend(c.B, background.B), 255,
			})
		}
	}
}

func drawLine(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	dx, dy := x1-x0, y1-y0
	steps := max(abs(dx), abs(dy))
	for i := 0; i <= steps; i++ {
		x, y := x0, y0
		if steps > 0 {
			x, y = x0+dx*i/steps, y0+dy*i/steps
		}
		img.SetRGBA(x, y, c)
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func titleFace(style FrameStyle, size int) (font.Face, error) {
	data, defaultSize := goregular.TTF, 16
	switch style {
	case FrameMacOS:
		data, defaultSize = gomedium.TTF, 17
	case FrameGnome:
		data, defaultSize = gomedium.TTF, 18
	}
	if size == 0 {
		size = defaultSize
	}
	parsed, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(parsed, &opentype.FaceOptions{
		Size: float64(size), DPI: 72, Hinting: font.HintingFull,
	})
}

// fitTitle truncates at rune boundaries, keeping space for an ellipsis.
func fitTitle(face font.Face, title string, width int) string {
	fits := func(s string) bool {
		bounds, advance := font.BoundString(face, s)
		return max(bounds.Max.X.Ceil(), advance.Ceil()) <= width
	}
	if fits(title) {
		return title
	}
	const ellipsis = "…"
	if !fits(ellipsis) {
		return ""
	}
	runes := []rune(title)
	low, high := 0, len(runes)
	for low < high {
		mid := (low + high + 1) / 2
		if fits(string(runes[:mid]) + ellipsis) {
			low = mid
		} else {
			high = mid - 1
		}
	}
	return string(runes[:low]) + ellipsis
}

func drawTitle(img *image.RGBA, face font.Face, title string, area image.Rectangle, centerX int, c, background color.RGBA, sharpen bool) {
	if area.Empty() {
		return
	}
	title = fitTitle(face, title, area.Dx())
	if title == "" {
		return
	}
	width := font.MeasureString(face, title)
	x := fixed.I(area.Min.X)
	if centerX >= 0 {
		x = fixed.I(centerX) - width/2
		x = max(fixed.I(area.Min.X), min(x, fixed.I(area.Max.X)-width))
	}
	metrics := face.Metrics()
	y := fixed.I((area.Min.Y+area.Max.Y)/2) + (metrics.Ascent-metrics.Descent)/2
	mask := image.NewAlpha(area)
	d := font.Drawer{Dst: mask, Src: image.White, Face: face, Dot: fixed.Point26_6{X: x, Y: y}}
	d.DrawString(title)

	// Limit text shades so antialiasing leaves room for the GIF's content palette.
	for py := area.Min.Y; py < area.Max.Y; py++ {
		for px := area.Min.X; px < area.Max.X; px++ {
			alpha := int(mask.AlphaAt(px, py).A)
			if sharpen {
				// Increase edge contrast without removing antialiasing.
				alpha = min(255, max(0, (alpha-64)*255/127))
			}
			level := (alpha*15 + 127) / 255
			if level == 0 {
				continue
			}
			blend := func(fg, bg uint8) uint8 {
				return uint8((int(fg)*level + int(bg)*(15-level) + 7) / 15)
			}
			img.SetRGBA(px, py, color.RGBA{
				blend(c.R, background.R), blend(c.G, background.G), blend(c.B, background.B), 255,
			})
		}
	}
}

func drawTitlebar(img *image.RGBA, style FrameStyle, theme frameTheme, win image.Rectangle, title string, face font.Face) {
	cy := win.Min.Y + frameBarH/2
	white := color.RGBA{0xf5, 0xf5, 0xf5, 255}

	switch style {
	case FrameMacOS:
		const (
			inset   = 20
			spacing = 30
			radius  = 8.25
		)
		radiusLimit := int(math.Ceil(radius))
		buttons := []color.RGBA{
			{255, 92, 96, 255},
			{250, 200, 0, 255},
			{53, 199, 89, 255},
		}
		for i, button := range buttons {
			x := win.Min.X + inset + i*spacing
			if x-radiusLimit < win.Min.X || x+radiusLimit >= win.Max.X {
				continue
			}
			fillSmoothCircle(img, x, cy, radius, button, theme.bar)
		}
		area := image.Rectangle{Min: image.Pt(win.Min.X+inset+2*spacing+radiusLimit+15, win.Min.Y), Max: image.Pt(win.Max.X-12, win.Min.Y+frameBarH)}
		drawTitle(img, face, title, area, (win.Min.X+win.Max.X)/2, theme.title, theme.bar, true)
	case FrameGnome:
		area := image.Rectangle{Min: image.Pt(win.Min.X+12, win.Min.Y), Max: image.Pt(win.Max.X-102, win.Min.Y+frameBarH)}
		drawTitle(img, face, title, area, (win.Min.X+win.Max.X)/2, theme.title, theme.bar, false)
		btn := color.RGBA{0x4a, 0x4a, 0x50, 255}
		for i := 0; i < 3; i++ {
			x := win.Max.X - 24 - (2-i)*30
			fillCircle(img, x, cy, 10, btn)
			switch i {
			case 0:
				drawLine(img, x-4, cy+3, x+4, cy+3, white)
			case 1:
				for k := -4; k <= 4; k++ {
					img.SetRGBA(x+k, cy-4, white)
					img.SetRGBA(x+k, cy+4, white)
					img.SetRGBA(x-4, cy+k, white)
					img.SetRGBA(x+4, cy+k, white)
				}
			case 2:
				drawLine(img, x-4, cy-4, x+4, cy+4, white)
				drawLine(img, x-4, cy+4, x+4, cy-4, white)
			}
		}
	case FrameWindows:
		area := image.Rectangle{Min: image.Pt(win.Min.X+14, win.Min.Y), Max: image.Pt(win.Max.X-128, win.Min.Y+frameBarH)}
		drawTitle(img, face, title, area, -1, theme.title, theme.bar, false)
		for i := 0; i < 3; i++ {
			x := win.Max.X - 23 - (2-i)*46
			switch i {
			case 0:
				drawLine(img, x-5, cy, x+5, cy, white)
			case 1:
				for k := -5; k <= 5; k++ {
					img.SetRGBA(x+k, cy-5, white)
					img.SetRGBA(x+k, cy+5, white)
					img.SetRGBA(x-5, cy+k, white)
					img.SetRGBA(x+5, cy+k, white)
				}
			case 2:
				drawLine(img, x-5, cy-5, x+5, cy+5, white)
				drawLine(img, x-5, cy+5, x+5, cy-5, white)
			}
		}
	}
}
