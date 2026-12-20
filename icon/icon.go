// Package icon 用纯代码绘制应用图标（深墨蓝圆角底板 + 白色尖括号 + 亮青色通道箭头），
// 既能作为网页 favicon，也能打包成多尺寸 .ico 供 exe 使用，全程不依赖任何二进制素材。
package icon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
)

var (
	colBg     = color.RGBA{0x0d, 0x1b, 0x38, 0xff} // 深墨蓝底板
	colBg2    = color.RGBA{0x12, 0x33, 0x66, 0xff} // 底板渐变
	colChev   = color.RGBA{0xff, 0xff, 0xff, 0xff} // 白色尖括号
	colAccent = color.RGBA{0x35, 0xe0, 0xff, 0xff} // 亮青色通道箭头
)

// PNG 绘制指定边长的图标并返回 PNG 编码结果。
func PNG(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	radius := s * 0.22
	pad := s * 0.02

	// 底板：圆角矩形 + 自上而下的轻微渐变
	for y := 0; y < size; y++ {
		t := float64(y) / math.Max(1, s-1)
		bg := mix(colBg, colBg2, t)
		for x := 0; x < size; x++ {
			cx, cy := float64(x)+0.5, float64(y)+0.5
			if a := roundedAlpha(cx, cy, pad, s-pad, radius); a > 0 {
				img.Set(x, y, blend(bg, alphaOf(img.At(x, y)), a))
			}
		}
	}

	// 尖括号 "<" 与 ">"
	thick := math.Max(0.8, s*0.045)
	paintLine(img, 0.40*s, 0.26*s, 0.26*s, 0.50*s, thick, colChev)
	paintLine(img, 0.26*s, 0.50*s, 0.40*s, 0.74*s, thick, colChev)
	paintLine(img, 0.60*s, 0.26*s, 0.74*s, 0.50*s, thick, colChev)
	paintLine(img, 0.74*s, 0.50*s, 0.60*s, 0.74*s, thick, colChev)

	// 斜向通道箭头（指向右上）：杆 + 实心三角箭头
	paintLine(img, 0.18*s, 0.82*s, 0.68*s, 0.32*s, thick*1.08, colAccent)
	paintTriangle(img,
		[2]float64{0.82 * s, 0.18 * s},
		[2]float64{0.760 * s, 0.403 * s},
		[2]float64{0.597 * s, 0.240 * s},
		colAccent)

	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

// ICO 把多个尺寸的 PNG 打包成 .ico（Vista 及以上支持 PNG 负载）。
func ICO(sizes []int) []byte {
	if len(sizes) == 0 {
		sizes = []int{16, 24, 32, 48, 64, 128, 256}
	}
	pngs := make([][]byte, len(sizes))
	for i, s := range sizes {
		pngs[i] = PNG(s)
	}

	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, uint16(0))          // reserved
	binary.Write(&buf, binary.LittleEndian, uint16(1))          // type: icon
	binary.Write(&buf, binary.LittleEndian, uint16(len(sizes))) // count

	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		d := byte(s)
		if s >= 256 {
			d = 0 // 256 在 ico 目录项里用 0 表示
		}
		buf.WriteByte(d) // width
		buf.WriteByte(d) // height
		buf.WriteByte(0) // 调色板数量
		buf.WriteByte(0) // reserved
		binary.Write(&buf, binary.LittleEndian, uint16(1))            // planes
		binary.Write(&buf, binary.LittleEndian, uint16(32))           // 位深
		binary.Write(&buf, binary.LittleEndian, uint32(len(pngs[i]))) // 负载长度
		binary.Write(&buf, binary.LittleEndian, uint32(offset))       // 负载偏移
		offset += len(pngs[i])
	}
	for _, p := range pngs {
		buf.Write(p)
	}
	return buf.Bytes()
}

// roundedAlpha 返回圆角矩形内部的覆盖度（0~1），用于边缘抗锯齿。
func roundedAlpha(x, y, min, max, r float64) float64 {
	if x < min || x > max || y < min || y > max {
		return 0
	}
	corners := [4][2]float64{{min + r, min + r}, {max - r, min + r}, {min + r, max - r}, {max - r, max - r}}
	for _, c := range corners {
		dx, dy := x-c[0], y-c[1]
		// 只有落在对应象限内才按圆角处理
		if (c[0] == min+r) == (dx < 0) && (c[1] == min+r) == (dy < 0) {
			if d := math.Hypot(dx, dy); d > r {
				if d > r+1 {
					return 0
				}
				return r + 1 - d
			}
		}
	}
	return 1
}

// paintLine 以给定半径绘制抗锯齿线段。
func paintLine(img *image.RGBA, x0, y0, x1, y1, radius float64, c color.RGBA) {
	minX := int(math.Floor(math.Min(x0, x1) - radius - 1))
	maxX := int(math.Ceil(math.Max(x0, x1) + radius + 1))
	minY := int(math.Floor(math.Min(y0, y1) - radius - 1))
	maxY := int(math.Ceil(math.Max(y0, y1) + radius + 1))
	b := img.Bounds()
	for y := max(minY, b.Min.Y); y < min(maxY, b.Max.Y); y++ {
		for x := max(minX, b.Min.X); x < min(maxX, b.Max.X); x++ {
			d := distToSegment(float64(x)+0.5, float64(y)+0.5, x0, y0, x1, y1)
			if cov := radius + 0.5 - d; cov > 0 {
				if cov > 1 {
					cov = 1
				}
				img.Set(x, y, blend(c, alphaOf(img.At(x, y)), cov))
			}
		}
	}
}

// paintTriangle 用 3×3 超采样填充三角形，边缘保持平滑。
func paintTriangle(img *image.RGBA, a, b, c [2]float64, col color.RGBA) {
	minX := int(math.Floor(math.Min(a[0], math.Min(b[0], c[0]))) - 1)
	maxX := int(math.Ceil(math.Max(a[0], math.Max(b[0], c[0]))) + 1)
	minY := int(math.Floor(math.Min(a[1], math.Min(b[1], c[1]))) - 1)
	maxY := int(math.Ceil(math.Max(a[1], math.Max(b[1], c[1]))) + 1)
	bounds := img.Bounds()
	const n = 3
	for y := max(minY, bounds.Min.Y); y < min(maxY, bounds.Max.Y); y++ {
		for x := max(minX, bounds.Min.X); x < min(maxX, bounds.Max.X); x++ {
			hits := 0
			for sy := 0; sy < n; sy++ {
				for sx := 0; sx < n; sx++ {
					px := float64(x) + (float64(sx)+0.5)/n
					py := float64(y) + (float64(sy)+0.5)/n
					if inTriangle(px, py, a, b, c) {
						hits++
					}
				}
			}
			if hits > 0 {
				cov := float64(hits) / (n * n)
				img.Set(x, y, blend(col, alphaOf(img.At(x, y)), cov))
			}
		}
	}
}

func inTriangle(px, py float64, a, b, c [2]float64) bool {
	d1 := sign(px, py, a, b)
	d2 := sign(px, py, b, c)
	d3 := sign(px, py, c, a)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func sign(px, py float64, p, q [2]float64) float64 {
	return (px-q[0])*(p[1]-q[1]) - (p[0]-q[0])*(py-q[1])
}

func distToSegment(px, py, x0, y0, x1, y1 float64) float64 {
	dx, dy := x1-x0, y1-y0
	if dx == 0 && dy == 0 {
		return math.Hypot(px-x0, py-y0)
	}
	t := ((px-x0)*dx + (py-y0)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(x0+t*dx), py-(y0+t*dy))
}

func alphaOf(c color.Color) float64 {
	_, _, _, a := c.RGBA()
	return float64(a) / 65535
}

// blend 把顶层颜色按 alpha 叠加到底层上。
func blend(top color.RGBA, baseAlpha, alpha float64) color.RGBA {
	if baseAlpha < 0 {
		baseAlpha = 0
	}
	outA := alpha + baseAlpha*(1-alpha)
	if outA <= 0 {
		return color.RGBA{}
	}
	mixf := func(t uint8) uint8 {
		v := float64(t) * alpha / outA
		return uint8(math.Min(255, math.Max(0, v+0.5)))
	}
	return color.RGBA{mixf(top.R), mixf(top.G), mixf(top.B), uint8(math.Min(255, outA*255+0.5))}
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	f := func(x, y uint8) uint8 {
		return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5)
	}
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), a.A}
}
