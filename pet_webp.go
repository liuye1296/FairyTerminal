package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/riff"
	"golang.org/x/image/webp"
)

// webpAnimSource 保存动画 WebP 解析后的只读压缩帧数据，可在多窗口间安全共享。
type webpAnimSource struct {
	width    int
	height   int
	frames   []webpAnimFrame
	duration time.Duration
}

// newDecoder 为单个播放窗口创建独立的流式解码器，仅复用一张画布，不缓存全部展开帧。
func (src *webpAnimSource) newDecoder() *webpAnimDecoder {
	return &webpAnimDecoder{
		src:    src,
		canvas: image.NewRGBA(image.Rect(0, 0, src.width, src.height)),
	}
}

// webpAnimDecoder 将动画 WebP（RIFF/VP8X/ANIM/ANMF）按帧解码为 ui.VideoFrame。
// 纯 Go 实现，复用 golang.org/x/image/webp 解码每一帧（含 VP8+ALPH 与 VP8L）。
type webpAnimDecoder struct {
	src         *webpAnimSource
	index       int
	canvas      *image.RGBA
	frameBuf    []byte
	prevRect    image.Rectangle
	prevDispose bool
}

type webpAnimFrame struct {
	x, y, w, h int
	duration   time.Duration
	dispose    bool
	noBlend    bool
	payload    []byte
}

func newWebPAnimDecoder(data []byte) (ui.VideoDecoder, error) {
	src, err := parseWebPAnim(data)
	if err != nil {
		return nil, err
	}
	return src.newDecoder(), nil
}

func parseWebPAnim(data []byte) (*webpAnimSource, error) {
	formType, r, err := riff.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("解析 WebP 容器失败：%w", err)
	}
	if formType != [4]byte{'W', 'E', 'B', 'P'} {
		return nil, fmt.Errorf("不是有效的 WebP 文件：%q", formType)
	}

	src := &webpAnimSource{}
	for {
		chunkID, chunkLen, chunkData, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("读取 WebP 数据块失败：%w", err)
		}
		switch chunkID {
		case [4]byte{'V', 'P', '8', 'X'}:
			if chunkLen < 10 {
				return nil, errors.New("WebP VP8X 数据块过短")
			}
			var buf [10]byte
			if _, err := io.ReadFull(chunkData, buf[:]); err != nil {
				return nil, err
			}
			src.width = readU24LE(buf[4:7]) + 1
			src.height = readU24LE(buf[7:10]) + 1

		case [4]byte{'A', 'N', 'M', 'F'}:
			if chunkLen < 16 {
				return nil, errors.New("WebP ANMF 数据块过短")
			}
			raw := make([]byte, chunkLen)
			if _, err := io.ReadFull(chunkData, raw); err != nil {
				return nil, err
			}
			flags := raw[15]
			src.frames = append(src.frames, webpAnimFrame{
				x:        readU24LE(raw[0:3]) * 2,
				y:        readU24LE(raw[3:6]) * 2,
				w:        readU24LE(raw[6:9]) + 1,
				h:        readU24LE(raw[9:12]) + 1,
				duration: time.Duration(readU24LE(raw[12:15])) * time.Millisecond,
				dispose:  flags&1 != 0,
				noBlend:  flags&2 != 0,
				payload:  raw[16:],
			})
		}
	}

	if len(src.frames) == 0 {
		return nil, errors.New("WebP 文件不包含动画帧")
	}
	if src.width <= 0 || src.height <= 0 {
		src.width, src.height = src.frames[0].w, src.frames[0].h
	}
	src.duration = src.totalDuration()
	return src, nil
}

func (d *webpAnimDecoder) Next() (ui.VideoFrame, error) {
	if d.index >= len(d.src.frames) {
		return ui.VideoFrame{}, io.EOF
	}
	if d.prevDispose {
		draw.Draw(d.canvas, d.prevRect, image.Transparent, image.Point{}, draw.Src)
	}
	f := d.src.frames[d.index]
	img, buf, err := decodeWebPFrame(d.frameBuf, f.payload, f.w, f.h)
	d.frameBuf = buf
	if err != nil {
		return ui.VideoFrame{}, fmt.Errorf("解码第 %d 帧失败：%w", d.index, err)
	}
	dstRect := image.Rect(f.x, f.y, f.x+f.w, f.y+f.h)
	op := draw.Over
	if f.noBlend {
		op = draw.Src
	}
	draw.Draw(d.canvas, dstRect, img, img.Bounds().Min, op)
	d.prevRect = dstRect
	d.prevDispose = f.dispose
	d.index++
	return ui.VideoFrame{Image: d.canvas, Duration: f.duration}, nil
}

func (d *webpAnimDecoder) Rewind() error {
	clear(d.canvas.Pix)
	d.index = 0
	d.prevRect = image.Rectangle{}
	d.prevDispose = false
	return nil
}

func (src *webpAnimSource) totalDuration() time.Duration {
	var total time.Duration
	for _, f := range src.frames {
		dur := f.duration
		if dur <= 0 {
			dur = 100 * time.Millisecond
		}
		total += dur
	}
	return total
}

func decodeWebPFrame(scratch, payload []byte, w, h int) (image.Image, []byte, error) {
	if len(payload) < 8 {
		return nil, scratch, errors.New("帧数据过短")
	}
	needVP8X := string(payload[:4]) == "ALPH"
	bodyLen := 4 + len(payload)
	if needVP8X {
		bodyLen += 18
	}
	need := 8 + bodyLen
	if cap(scratch) < need {
		scratch = make([]byte, 0, need)
	}
	buf := scratch[:0]
	buf = append(buf, 'R', 'I', 'F', 'F')
	buf = binary.LittleEndian.AppendUint32(buf, uint32(bodyLen))
	buf = append(buf, 'W', 'E', 'B', 'P')
	if needVP8X {
		buf = append(buf, 'V', 'P', '8', 'X')
		buf = binary.LittleEndian.AppendUint32(buf, 10)
		buf = append(buf, 0x10, 0, 0, 0) // 启用 Alpha 通道标记
		buf = appendU24LE(buf, w-1)
		buf = appendU24LE(buf, h-1)
	}
	buf = append(buf, payload...)
	img, err := webp.Decode(bytes.NewReader(buf))
	return img, buf, err
}

func readU24LE(b []byte) int {
	return int(b[0]) | int(b[1])<<8 | int(b[2])<<16
}

func appendU24LE(dst []byte, v int) []byte {
	return append(dst, byte(v), byte(v>>8), byte(v>>16))
}
