package main

// Generates the Mimic app icon: a rounded glass tile with the brand gradient,
// a specular highlight and a record/loop mark. Pure stdlib, no assets.
//
//	go run ./tools/icon      → writes icon.png (256) and icon.ico (multi-size)

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

const supersample = 4

type rgb struct{ r, g, b float64 }

var stops = []rgb{
	{0x4f / 255.0 * 255, 0x6b, 0xff}, // indigo
	{0x17, 0xd4, 0xd0},               // teal
	{0xff, 0x4f, 0xa8},               // magenta
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func mix(a, b rgb, t float64) rgb {
	return rgb{lerp(a.r, b.r, t), lerp(a.g, b.g, t), lerp(a.b, b.b, t)}
}

// gradient samples the three-stop brand gradient along a diagonal.
func gradient(diag float64) rgb {
	t := math.Max(0, math.Min(1, diag))
	if t < 0.5 {
		return mix(stops[0], stops[1], t/0.5)
	}
	return mix(stops[1], stops[2], (t-0.5)/0.5)
}

// roundedBox returns a signed distance to a rounded square edge (negative = inside).
func roundedBox(x, y, half, radius float64) float64 {
	dx := math.Abs(x) - (half - radius)
	dy := math.Abs(y) - (half - radius)
	ax := math.Max(dx, 0)
	ay := math.Max(dy, 0)
	return math.Hypot(ax, ay) + math.Min(math.Max(dx, dy), 0) - radius
}

func draw(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	center := s / 2
	half := s/2 - s*0.035
	radius := s * 0.235

	ringOuter := s * 0.325
	ringInner := s * 0.232
	dotRadius := s * 0.098

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			x := float64(px) + 0.5
			y := float64(py) + 0.5

			d := roundedBox(x-center, y-center, half, radius)
			coverage := clamp01(0.5 - d) // 1px feather
			if coverage <= 0 {
				continue
			}

			diag := (x + y) / (2 * s)
			c := gradient(diag)

			// specular highlight from the top-left facet
			hx, hy := (x-s*0.30)/(s*0.55), (y-s*0.16)/(s*0.42)
			glow := math.Max(0, 1-math.Hypot(hx, hy))
			glow = glow * glow * 0.55
			c = mix(c, rgb{255, 255, 255}, glow)

			// settle the bottom edge into shadow
			shade := clamp01((y/s - 0.55) / 0.5)
			c = mix(c, rgb{10, 8, 24}, shade*0.34)

			// glass rim
			rim := 1 - clamp01(math.Abs(d+1.2)/1.9)
			c = mix(c, rgb{255, 255, 255}, rim*0.5)

			r, g, b := uint8(clamp01(c.r/255)*255), uint8(clamp01(c.g/255)*255), uint8(clamp01(c.b/255)*255)

			// record / loop mark
			dx, dy := x-center, y-center
			dist := math.Hypot(dx, dy)
			angle := math.Atan2(dy, dx) * 180 / math.Pi // -180..180, 0 = right
			onRing := dist <= ringOuter && dist >= ringInner
			inGap := angle > -78 && angle < -42
			if (onRing && !inGap) || dist <= dotRadius {
				r, g, b = 255, 255, 255
			}

			img.SetNRGBA(px, py, color.NRGBA{r, g, b, uint8(coverage * 255)})
		}
	}
	return img
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// resample does an area average down to size, which is what makes the small
// sizes of an icon stay clean.
func resample(src *image.NRGBA, size int) *image.NRGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		y0 := y * sh / size
		y1 := (y + 1) * sh / size
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < size; x++ {
			x0 := x * sw / size
			x1 := (x + 1) * sw / size
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, a, n float64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					c := src.NRGBAAt(sx, sy)
					af := float64(c.A) / 255
					r += float64(c.R) * af
					g += float64(c.G) * af
					bl += float64(c.B) * af
					a += float64(c.A)
					n++
				}
			}
			if n == 0 {
				continue
			}
			avgA := a / n
			// un-premultiply so edges keep their colour instead of darkening
			alphaSum := a / 255
			if alphaSum < 0.0001 {
				dst.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 0})
				continue
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Min(255, r/alphaSum)),
				G: uint8(math.Min(255, g/alphaSum)),
				B: uint8(math.Min(255, bl/alphaSum)),
				A: uint8(avgA),
			})
		}
	}
	return dst
}

func encodePNG(img *image.NRGBA) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

type icoEntry struct {
	size int
	data []byte
}

func writeICO(path string, entries []icoEntry) error {
	var out bytes.Buffer

	// ICONDIR
	binary.Write(&out, binary.LittleEndian, uint16(0)) // reserved
	binary.Write(&out, binary.LittleEndian, uint16(1)) // type: icon
	binary.Write(&out, binary.LittleEndian, uint16(len(entries)))

	offset := 6 + 16*len(entries)
	for _, e := range entries {
		dim := byte(e.size)
		if e.size >= 256 {
			dim = 0
		}
		out.WriteByte(dim)         // width
		out.WriteByte(dim)         // height
		out.WriteByte(0)           // palette count
		out.WriteByte(0)           // reserved
		binary.Write(&out, binary.LittleEndian, uint16(1))  // planes
		binary.Write(&out, binary.LittleEndian, uint16(32)) // bpp
		binary.Write(&out, binary.LittleEndian, uint32(len(e.data)))
		binary.Write(&out, binary.LittleEndian, uint32(offset))
		offset += len(e.data)
	}
	for _, e := range entries {
		out.Write(e.data)
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

func main() {
	big := draw(256 * supersample)
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	entries := make([]icoEntry, 0, len(sizes))
	var png256 []byte
	for _, s := range sizes {
		data := encodePNG(resample(big, s))
		entries = append(entries, icoEntry{size: s, data: data})
		if s == 256 {
			png256 = data
		}
	}
	if err := os.WriteFile("icon.png", png256, 0o644); err != nil {
		panic(err)
	}
	if err := writeICO("icon.ico", entries); err != nil {
		panic(err)
	}
}
