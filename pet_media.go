package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/webp"
)

// petMedia 封装一段宠物动画或静态图片解码后的元信息与解码器。
type petMedia struct {
	decoder    ui.VideoDecoder
	newDecoder func() ui.VideoDecoder
	width      int
	height     int
	frameCount int
	duration   time.Duration
	animated   bool
}

// decodePetMedia 根据文件头识别并解码宠物素材，支持动画 WebP、静态 WebP、GIF 与 PNG。
func decodePetMedia(data []byte) (petMedia, error) {
	media, err := parsePetMedia(data)
	if err != nil {
		return petMedia{}, err
	}
	media.decoder = media.newDecoder()
	return media, nil
}

// parsePetMedia 解析宠物素材的只读元信息与解码器工厂，不提前分配合成画布。
func parsePetMedia(data []byte) (petMedia, error) {
	if len(data) < 8 {
		return petMedia{}, errors.New("宠物素材文件过短")
	}
	switch {
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return decodeWebPMedia(data)
	case bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")):
		return decodeGIFMedia(data)
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return decodePNGMedia(data)
	default:
		return petMedia{}, errors.New("不支持的图片格式，仅支持 WebP、GIF 与 PNG")
	}
}

func decodeWebPMedia(data []byte) (petMedia, error) {
	if src, err := parseWebPAnim(data); err == nil {
		return petMedia{
			newDecoder: func() ui.VideoDecoder { return src.newDecoder() },
			width:      src.width,
			height:     src.height,
			frameCount: len(src.frames),
			duration:   src.duration,
			animated:   len(src.frames) > 1,
		}, nil
	}
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		return petMedia{}, fmt.Errorf("解码 WebP 失败：%w", err)
	}
	return newStaticPetMedia(img)
}

func decodePNGMedia(data []byte) (petMedia, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return petMedia{}, fmt.Errorf("解码 PNG 失败：%w", err)
	}
	return newStaticPetMedia(img)
}

func newStaticPetMedia(img image.Image) (petMedia, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return petMedia{}, errors.New("图片尺寸无效")
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return petMedia{
		newDecoder: func() ui.VideoDecoder { return &staticImageDecoder{img: rgba} },
		width:      w,
		height:     h,
		frameCount: 1,
		animated:   false,
	}, nil
}

// staticImageDecoder 将单帧静态图片包装为 ui.VideoDecoder。
type staticImageDecoder struct {
	img  *image.RGBA
	done bool
}

func (d *staticImageDecoder) Next() (ui.VideoFrame, error) {
	if d.done {
		return ui.VideoFrame{}, io.EOF
	}
	d.done = true
	return ui.VideoFrame{Image: d.img, Duration: 100 * time.Millisecond}, nil
}

func (d *staticImageDecoder) Rewind() error {
	d.done = false
	return nil
}

func decodeGIFMedia(data []byte) (petMedia, error) {
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return petMedia{}, fmt.Errorf("解码 GIF 失败：%w", err)
	}
	if len(g.Image) == 0 {
		return petMedia{}, errors.New("GIF 文件不包含任何帧")
	}
	w, h := g.Config.Width, g.Config.Height
	if w <= 0 || h <= 0 {
		b := g.Image[0].Bounds()
		w, h = b.Dx(), b.Dy()
	}
	if w <= 0 || h <= 0 {
		return petMedia{}, errors.New("GIF 尺寸无效")
	}
	var total time.Duration
	for i := range g.Image {
		total += gifFrameDuration(g.Delay, i)
	}
	return petMedia{
		newDecoder: func() ui.VideoDecoder {
			return &gifAnimDecoder{
				g:      g,
				width:  w,
				height: h,
				canvas: image.NewRGBA(image.Rect(0, 0, w, h)),
			}
		},
		width:      w,
		height:     h,
		frameCount: len(g.Image),
		duration:   total,
		animated:   len(g.Image) > 1,
	}, nil
}

func gifFrameDuration(delays []int, index int) time.Duration {
	var cs int
	if index < len(delays) {
		cs = delays[index]
	}
	// GIF 规范中 0 或极小延迟通常按 100ms 播放。
	if cs <= 1 {
		return 100 * time.Millisecond
	}
	return time.Duration(cs) * 10 * time.Millisecond
}

// gifAnimDecoder 按帧合成并输出 GIF 动画帧。
type gifAnimDecoder struct {
	g           *gif.GIF
	width       int
	height      int
	index       int
	canvas      *image.RGBA
	prevCanvas  *image.RGBA
	prevRect    image.Rectangle
	prevDispose byte
}

func (d *gifAnimDecoder) Next() (ui.VideoFrame, error) {
	if d.index >= len(d.g.Image) {
		return ui.VideoFrame{}, io.EOF
	}
	switch d.prevDispose {
	case gif.DisposalBackground:
		draw.Draw(d.canvas, d.prevRect, image.Transparent, image.Point{}, draw.Src)
	case gif.DisposalPrevious:
		if d.prevCanvas != nil {
			copy(d.canvas.Pix, d.prevCanvas.Pix)
		}
	}

	frame := d.g.Image[d.index]
	var disposal byte
	if d.index < len(d.g.Disposal) {
		disposal = d.g.Disposal[d.index]
	}
	if disposal == gif.DisposalPrevious {
		if d.prevCanvas == nil {
			d.prevCanvas = image.NewRGBA(d.canvas.Bounds())
		}
		copy(d.prevCanvas.Pix, d.canvas.Pix)
	}

	draw.Draw(d.canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
	d.prevRect = frame.Bounds()
	d.prevDispose = disposal
	dur := gifFrameDuration(d.g.Delay, d.index)
	d.index++
	return ui.VideoFrame{Image: d.canvas, Duration: dur}, nil
}

func (d *gifAnimDecoder) Rewind() error {
	clear(d.canvas.Pix)
	d.index = 0
	d.prevCanvas = nil
	d.prevRect = image.Rectangle{}
	d.prevDispose = 0
	return nil
}
