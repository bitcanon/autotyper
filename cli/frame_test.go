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
		style    FrameStyle
		left     int
		right    int
		centered bool
	}{
		{FrameMacOS, 78, 12, true},
		{FrameGnome, 12, 102, true},
		{FrameWindows, 14, 128, false},
	}
	for _, tt := range tests {
		t.Run(string(tt.style), func(t *testing.T) {
			win := image.Rect(20, 20, 420, 158)
			theme := frameThemes[tt.style]
			render := func(title string) *image.RGBA {
				img := image.NewRGBA(image.Rect(0, 0, 440, 178))
				for y := win.Min.Y; y < win.Min.Y+frameBarH; y++ {
					for x := win.Min.X; x < win.Max.X; x++ {
						img.SetRGBA(x, y, theme.bar)
					}
				}
				if err := drawTitlebar(img, tt.style, theme, win, title); err != nil {
					t.Fatal(err)
				}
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
			if err := drawTitlebar(without, tt.style, theme, narrow, ""); err != nil {
				t.Fatal(err)
			}
			if err := drawTitlebar(with, tt.style, theme, narrow, "A long title"); err != nil {
				t.Fatal(err)
			}
			if string(with.Pix) != string(without.Pix) {
				t.Error("title drawn without sufficient room for controls")
			}

			// Centered styles can shift a title away from controls in a narrower window.
			if tt.centered {
				narrow = image.Rect(20, 20, 170, 158)
				without, with = image.NewRGBA(empty.Rect), image.NewRGBA(empty.Rect)
				if err := drawTitlebar(without, tt.style, theme, narrow, ""); err != nil {
					t.Fatal(err)
				}
				if err := drawTitlebar(with, tt.style, theme, narrow, "Terminal"); err != nil {
					t.Fatal(err)
				}
				if string(with.Pix) == string(without.Pix) {
					t.Error("title omitted despite available space")
				}
			}
		})
	}
}

func TestFitTitle(t *testing.T) {
	face, err := titleFace(FrameMacOS)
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
		for x := frameMargin + 78; x < frameMargin+300-78; x++ {
			c := color.RGBAModel.Convert(im.At(x, y)).(color.RGBA)
			if c != theme.bar {
				shades[c] = true
			}
		}
	}
	if len(shades) < 3 || len(shades) > 15 {
		t.Errorf("encoded title has %d shades, want 3–15", len(shades))
	}
}
