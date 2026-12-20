package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// faviconPNG 是运行时绘制的 64×64 PNG 图标，直接由浏览器加载（/favicon.ico）。
// 用代码绘制而非内嵌图片，既避免二进制资源，也让 exe 体积保持最小。
var faviconPNG = buildFavicon(64)

var (
	colBg     = color.RGBA{0x0d, 0x1b, 0x38, 0xff} // 深墨蓝底板
	colBg2    = color.RGBA{0x12, 0x33, 0x66, 0xff} // 底板渐变
	colChev   = color.RGBA{0xff, 0xff, 0xff, 0xff} // 白色尖括号
	colAccent = color.RGBA{0x35, 0xe0, 0xff, 0xff} // 亮青色通道箭头
)

// buildFavicon 绘制图标：圆角深色底板 + 白色尖括号 + 斜穿通道箭头。
func buildFavicon(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	radius := s * 0.22
	pad := s * 0.02

	// 底板：圆角矩形 + 自上而下的轻微渐变
	for y := 0; y < size; y++ {
		t := float64(y) / (s - 1)
		bg := mix(colBg, colBg2, t)
		for x := 0; x < size; x++ {
			cx, cy := float64(x)+0.5, float64(y)+0.5
			a := roundedAlpha(cx, cy, pad, s-pad, radius)
			if a > 0 {
				img.Set(x, y, blend(bg, alphaOf(img.At(x, y)), a))
			}
		}
	}

	// 尖括号 "<" 与 ">"
	thick := s * 0.055
	paintLine(img, 0.42*s, 0.28*s, 0.28*s, 0.5*s, thick, colChev)
	paintLine(img, 0.28*s, 0.5*s, 0.42*s, 0.72*s, thick, colChev)
	paintLine(img, 0.58*s, 0.28*s, 0.72*s, 0.5*s, thick, colChev)
	paintLine(img, 0.72*s, 0.5*s, 0.58*s, 0.72*s, thick, colChev)

	// 斜向通道箭头（右上方向）
	paintLine(img, 0.20*s, 0.80*s, 0.78*s, 0.22*s, thick*0.78, colAccent)
	paintLine(img, 0.78*s, 0.22*s, 0.55*s, 0.24*s, thick*0.72, colAccent)
	paintLine(img, 0.78*s, 0.22*s, 0.76*s, 0.45*s, thick*0.72, colAccent)

	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

// roundedAlpha 返回圆角矩形内部的覆盖度（0~1），用于边缘抗锯齿。
func roundedAlpha(x, y, min, max, r float64) float64 {
	if x < min || x > max || y < min || y > max {
		return 0
	}
	corners := [4][2]float64{{min + r, min + r}, {max - r, min + r}, {min + r, max - r}, {max - r, max - r}}
	for _, c := range corners {
		// 只在对应象限内才按圆角处理
		dx, dy := x-c[0], y-c[1]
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

func distToSegment(px, py, x0, y0, x1, y1 float64) float64 {
	dx, dy := x1-x0, y1-y0
	if dx == 0 && dy == 0 {
		return math.Hypot(px-x0, py-y0)
	}
	t := ((px-x0)*dx + (py-y0)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(x0+t*dx), py-(y0+t*dy))
}

// alphaOf 取当前像素的不透明度（0~1），用于叠加。
func alphaOf(c color.Color) float64 {
	_, _, _, a := c.RGBA()
	return float64(a) / 65535
}

// blend 把顶层颜色按 alpha 叠加到底层上（底层已有内容的区域保持不透明叠加）。
func blend(top color.RGBA, baseAlpha, alpha float64) color.RGBA {
	if baseAlpha <= 0 {
		baseAlpha = 0
	}
	outA := alpha + baseAlpha*(1-alpha)
	if outA <= 0 {
		return color.RGBA{}
	}
	mixf := func(t, b uint8) uint8 {
		v := (float64(t)*alpha + float64(b)*baseAlpha*(1-alpha)) / outA
		return uint8(math.Min(255, math.Max(0, v+0.5)))
	}
	return color.RGBA{mixf(top.R, 0), mixf(top.G, 0), mixf(top.B, 0), uint8(math.Min(255, outA*255+0.5))}
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	f := func(x, y uint8) uint8 {
		return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5)
	}
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), a.A}
}
