package cli

import (
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/image/font"
)

func TestTitleLayout(t *testing.T) {
	tests := []struct {
		style          FrameStyle
		left           int
		right          int
		centered       bool
		minTitleHeight int
	}{
		{FrameMacOS, 104, 12, true, 12},
		{FrameGnome, 12, 102, true, 13},
		{FrameWindows, 14, 128, false, 11},
	}
	for _, tt := range tests {
		t.Run(string(tt.style), func(t *testing.T) {
			win := image.Rect(20, 20, 420, 158)
			theme := frameThemes[tt.style]
			face, err := titleFace(tt.style, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer face.Close()
			render := func(title string) *image.RGBA {
				img := image.NewRGBA(image.Rect(0, 0, 440, 178))
				for y := win.Min.Y; y < win.Min.Y+frameBarH; y++ {
					for x := win.Min.X; x < win.Max.X; x++ {
						img.SetRGBA(x, y, theme.bar)
					}
				}
				drawTitlebar(img, tt.style, theme, win, title, face)
				return img
			}
			empty := render("")
			short := render("Terminal")
			long := render(strings.Repeat("Café ", 100))
			for name, img := range map[string]*image.RGBA{"short": short, "long": long} {
				var bounds image.Rectangle
				shades := map[color.RGBA]bool{}
				for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
					for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
						if img.RGBAAt(x, y) != empty.RGBAAt(x, y) {
							bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
							shades[img.RGBAAt(x, y)] = true
						}
					}
				}
				allowed := image.Rect(win.Min.X+tt.left, win.Min.Y, win.Max.X-tt.right, win.Min.Y+frameBarH)
				if bounds.Empty() || !bounds.In(allowed) {
					t.Errorf("%s title bounds %v outside %v", name, bounds, allowed)
				}
				if len(shades) < 3 || len(shades) > 15 {
					t.Errorf("%s title has %d shades, want 3–15", name, len(shades))
				}
				if name == "short" && bounds.Dy() < tt.minTitleHeight {
					t.Errorf("short title height = %d, want at least %d", bounds.Dy(), tt.minTitleHeight)
				}
				if name == "short" && tt.centered {
					delta := bounds.Min.X + bounds.Max.X - win.Min.X - win.Max.X
					if delta < -6 || delta > 6 {
						t.Errorf("short title not centered: bounds %v in %v", bounds, win)
					}
				}
			}

			// A window narrower than the reserved control space must not draw a title.
			narrow := image.Rect(20, 20, 100, 158)
			without, with := image.NewRGBA(empty.Rect), image.NewRGBA(empty.Rect)
			drawTitlebar(without, tt.style, theme, narrow, "", face)
			drawTitlebar(with, tt.style, theme, narrow, "A long title", face)
			if string(with.Pix) != string(without.Pix) {
				t.Error("title drawn without sufficient room for controls")
			}

			// Centered styles can shift a title away from controls in a narrower window.
			if tt.centered {
				narrow = image.Rect(20, 20, 170, 158)
				without, with = image.NewRGBA(empty.Rect), image.NewRGBA(empty.Rect)
				drawTitlebar(without, tt.style, theme, narrow, "", face)
				drawTitlebar(with, tt.style, theme, narrow, "Terminal", face)
				if string(with.Pix) == string(without.Pix) {
					t.Error("title omitted despite available space")
				}
			}
		})
	}
}

func TestFitTitle(t *testing.T) {
	face, err := titleFace(FrameMacOS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	title := "Café déjà vu"
	if got := fitTitle(face, title, 200); got != title {
		t.Fatalf("short title = %q, want %q", got, title)
	}
	got := fitTitle(face, title, 40)
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "…") || font.MeasureString(face, got).Ceil() > 40 {
		t.Errorf("invalid truncated title %q", got)
	}
	if got := fitTitle(face, title, 1); got != "" {
		t.Errorf("title in one pixel = %q, want empty", got)
	}
}

func TestApplyWindowFrameTitleSize(t *testing.T) {
	render := func(size int) (image.Rectangle, int) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "frame.gif")
		content := color.RGBA{10, 20, 30, 255}
		src := image.NewPaletted(image.Rect(0, 0, 400, 10), color.Palette{content})
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := gif.EncodeAll(f, &gif.GIF{Image: []*image.Paletted{src}, Delay: []int{1}}); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := ApplyWindowFrameWithTitleSize(path, FrameMacOS, "Terminal", size); err != nil {
			t.Fatal(err)
		}
		f, err = os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		out, err := gif.DecodeAll(f)
		if err != nil {
			t.Fatal(err)
		}
		img := out.Image[0]
		barHeight := img.Rect.Dy() - 2*frameMargin - src.Rect.Dy()
		var bounds image.Rectangle
		for y := frameMargin; y < frameMargin+barHeight; y++ {
			for x := frameMargin + 104; x < frameMargin+400-12; x++ {
				c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
				if c != frameThemes[FrameMacOS].bar {
					bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if got := color.RGBAModel.Convert(img.At(frameMargin+1, frameMargin+barHeight+1)); got != content {
			t.Errorf("content color = %v, want %v", got, content)
		}
		if bounds.Empty() || bounds.Min.Y <= frameMargin || bounds.Max.Y >= frameMargin+barHeight {
			t.Errorf("title bounds %v touch or exceed bar of height %d", bounds, barHeight)
		}
		return bounds, barHeight
	}

	small, smallBar := render(16)
	large, largeBar := render(28)
	if large.Dy() <= small.Dy() || largeBar != smallBar || largeBar != frameBarH {
		t.Errorf("unexpected title or bar size: %v/%d vs %v/%d", small, smallBar, large, largeBar)
	}

	for _, size := range []int{-1, 29} {
		if err := ApplyWindowFrameWithTitleSize("unused.gif", FrameNone, "", size); err == nil {
			t.Errorf("size %d: expected an error", size)
		}
	}
}

func TestLargestTitleFitsBar(t *testing.T) {
	for _, style := range []FrameStyle{FrameMacOS, FrameGnome, FrameWindows} {
		t.Run(string(style), func(t *testing.T) {
			face, err := titleFace(style, 28)
			if err != nil {
				t.Fatal(err)
			}
			defer face.Close()
			full := image.NewRGBA(image.Rect(0, 0, 400, 100))
			clipped := image.NewRGBA(full.Rect)
			theme := frameThemes[style]
			drawTitle(full, face, "ÅgjÉ", full.Rect, -1, theme.title, theme.bar, style == FrameMacOS)
			drawTitle(clipped, face, "ÅgjÉ", image.Rect(0, 31, 400, 69), -1, theme.title, theme.bar, style == FrameMacOS)
			if string(full.Pix) != string(clipped.Pix) {
				t.Error("largest title is clipped by the title bar")
			}
		})
	}
}

func TestMacOSTitleEdgeContrast(t *testing.T) {
	face, err := titleFace(FrameMacOS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	theme := frameThemes[FrameMacOS]
	area := image.Rect(0, 0, 240, frameBarH)
	normal, sharp := image.NewRGBA(area), image.NewRGBA(area)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			normal.SetRGBA(x, y, theme.bar)
			sharp.SetRGBA(x, y, theme.bar)
		}
	}
	drawTitle(normal, face, "Terminal", area, -1, theme.title, theme.bar, false)
	drawTitle(sharp, face, "Terminal", area, -1, theme.title, theme.bar, true)
	var darker, brighter, intermediate, crispEdge bool
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			a, b := normal.RGBAAt(x, y), sharp.RGBAAt(x, y)
			darker = darker || b.R < a.R
			brighter = brighter || b.R > a.R
			intermediate = intermediate || (b.R > theme.bar.R && b.R < theme.title.R)
			crispEdge = crispEdge || (a.R >= theme.bar.R+20 && b.R == theme.bar.R)
		}
	}
	if !darker || !brighter || !intermediate || !crispEdge {
		t.Errorf("title edges lack contrast or antialiasing: darker=%v brighter=%v intermediate=%v crisp=%v", darker, brighter, intermediate, crispEdge)
	}
}

func TestMacOSButtonsStayInsideNarrowWindow(t *testing.T) {
	face, err := titleFace(FrameMacOS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	win := image.Rect(20, 20, 100, 58)
	img := image.NewRGBA(image.Rect(0, 0, 140, 80))
	drawTitlebar(img, FrameMacOS, frameThemes[FrameMacOS], win, "", face)
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if !image.Pt(x, y).In(win) && img.RGBAAt(x, y).A != 0 {
				t.Fatalf("button drawn outside narrow window at (%d, %d)", x, y)
			}
		}
	}
}

func TestApplyWindowFrameTitlePalette(t *testing.T) {
	pal := color.Palette{color.RGBA{10, 20, 30, 255}, color.RGBA{200, 150, 100, 255}}
	src := image.NewPaletted(image.Rect(0, 0, 300, 10), pal)
	src.SetColorIndex(1, 1, 1)
	path := filepath.Join(t.TempDir(), "frame.gif")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := gif.EncodeAll(f, &gif.GIF{Image: []*image.Paletted{src}, Delay: []int{7}}); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ApplyWindowFrame(path, FrameMacOS, "Terminal"); err != nil {
		t.Fatal(err)
	}
	f, err = os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Image) != 1 || out.Delay[0] != 7 {
		t.Fatalf("unexpected frames or delays: %d %v", len(out.Image), out.Delay)
	}
	im := out.Image[0]
	if got := color.RGBAModel.Convert(im.At(frameMargin+1, frameMargin+frameBarH+1)); got != pal[1] {
		t.Errorf("content color = %v, want %v", got, pal[1])
	}
	shades := map[color.RGBA]bool{}
	theme := frameThemes[FrameMacOS]
	for y := frameMargin; y < frameMargin+frameBarH; y++ {
		for x := frameMargin + 104; x < frameMargin+300-78; x++ {
			c := color.RGBAModel.Convert(im.At(x, y)).(color.RGBA)
			if c != theme.bar {
				shades[c] = true
			}
		}
	}
	if len(shades) < 3 || len(shades) > 15 {
		t.Errorf("encoded title has %d shades, want 3–15", len(shades))
	}

	for i, want := range []color.RGBA{{255, 92, 96, 255}, {250, 200, 0, 255}, {53, 199, 89, 255}} {
		cx, cy := frameMargin+20+i*30, frameMargin+frameBarH/2
		buttonShades := map[color.RGBA]bool{}
		var bounds image.Rectangle
		for dy := -9; dy <= 9; dy++ {
			for dx := -9; dx <= 9; dx++ {
				c := color.RGBAModel.Convert(im.At(cx+dx, cy+dy)).(color.RGBA)
				buttonShades[c] = true
				if c != theme.bar {
					bounds = bounds.Union(image.Rect(cx+dx, cy+dy, cx+dx+1, cy+dy+1))
				}
				if c != color.RGBAModel.Convert(im.At(cx-dx, cy+dy)).(color.RGBA) ||
					c != color.RGBAModel.Convert(im.At(cx+dy, cy+dx)).(color.RGBA) {
					t.Fatalf("button %d is not symmetric at (%d, %d)", i, dx, dy)
				}
			}
		}
		if got := color.RGBAModel.Convert(im.At(cx, cy)); got != want {
			t.Errorf("button %d center = %v, want %v", i, got, want)
		}
		if len(buttonShades) < 4 || len(buttonShades) > 9 {
			t.Errorf("button %d has %d shades, want 4–9", i, len(buttonShades))
		}
		if bounds.Dx() != 17 || bounds.Dy() != 17 {
			t.Errorf("button %d bounds = %v, want 17x17", i, bounds)
		}
		edge := color.RGBAModel.Convert(im.At(cx+7, cy)).(color.RGBA)
		if edge != want {
			t.Errorf("button %d has an unwanted inner border: %v", i, edge)
		}
		outer := color.RGBAModel.Convert(im.At(cx+8, cy)).(color.RGBA)
		if outer == want || outer == theme.bar {
			t.Errorf("button %d edge is not antialiased: %v", i, outer)
		}
		if i == 0 {
			var diameter float64
			for dx := -9; dx <= 9; dx++ {
				c := color.RGBAModel.Convert(im.At(cx+dx, cy)).(color.RGBA)
				diameter += float64(int(c.R)-int(theme.bar.R)) / float64(int(want.R)-int(theme.bar.R))
			}
			if diameter < 18*0.90 || diameter > 18*0.95 {
				t.Errorf("button diameter = %.2f pixels, want 5–10%% smaller than 18", diameter)
			}
		}
	}
}
