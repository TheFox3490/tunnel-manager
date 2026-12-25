//go:build ignore

// go run scripts/icon.go
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	im := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			u, v := float64(x-512), float64(y-512)
			if math.Hypot(math.Max(0, math.Abs(u)-232), math.Max(0, math.Abs(v)-232)) > 192 {
				continue
			}
			c := color.RGBA{20, uint8(115 - y/12), uint8(210 - y/10), 255}
			r := math.Hypot(u, math.Min(v-26, 0))
			if v <= 235 {
				if r < 280 && r > 196 {
					c = color.RGBA{244, 251, 255, 255}
				}
				if r < 142 && r > 62 {
					c = color.RGBA{73, 235, 215, 255}
				}
			}
			im.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create("icon.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err = png.Encode(f, im); err != nil {
		panic(err)
	}
}
