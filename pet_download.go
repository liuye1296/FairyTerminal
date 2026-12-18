package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"image"
	"image/draw"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

//go:embed assets/pet/previews/*.webp
var petPreviewFiles embed.FS

// remotePetSpec 描述一个默认展示、但按需从 GitHub Releases 下载的官方宠物包。
type remotePetSpec struct {
	id          string
	name        string
	previewFile string
	url         string
	sha256      string
	maxBytes    int64
}

var officialRemotePets = []remotePetSpec{
	{
		id:          "claude",
		name:        "Claude 大小姐",
		previewFile: "assets/pet/previews/claude.webp",
		url:         githubReleasesURL + "/download/pet-claude-v1/claude-pet.zip",
		sha256:      "eb65391aa247f0bdce589050d8be0dfdbdcbcbd0b98b6060a216cdaed3122751",
		maxBytes:    32 << 20,
	},
	{
		id:          "qwen",
		name:        "Qwen · 千问",
		previewFile: "assets/pet/previews/qwen.webp",
		url:         githubReleasesURL + "/download/pet-qwen-v1/qwen-pet.zip",
		sha256:      "278329f6fa0cd824448b21d08dc8330b2709c113ad077f871d745ea4b3c1c8f8",
		maxBytes:    16 << 20,
	},
}

// downloadRemotePetFn 允许单元测试替换远程下载行为。
var downloadRemotePetFn = downloadRemotePet

func findRemotePetSpec(id string) (remotePetSpec, bool) {
	for _, spec := range officialRemotePets {
		if spec.id == id {
			return spec, true
		}
	}
	return remotePetSpec{}, false
}

func (s remotePetSpec) previewImage() (*image.RGBA, error) {
	data, err := petPreviewFiles.ReadFile(s.previewFile)
	if err != nil {
		return nil, err
	}
	media, err := decodePetMedia(data)
	if err != nil {
		return nil, err
	}
	frame, err := media.decoder.Next()
	if err != nil {
		return nil, err
	}
	b := frame.Image.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), frame.Image, b.Min, draw.Src)
	return dst, nil
}

func downloadRemotePet(spec remotePetSpec) error {
	client := &http.Client{Timeout: 120 * time.Second}
	response, err := client.Get(spec.url)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("下载宠物 %s 失败：%s", spec.id, response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, spec.maxBytes+1))
	if err != nil {
		return err
	}
	return installRemotePetArchive(spec, data)
}

func installRemotePetArchive(spec remotePetSpec, data []byte) error {
	if int64(len(data)) > spec.maxBytes || fmt.Sprintf("%x", sha256.Sum256(data)) != spec.sha256 {
		return fmt.Errorf("%w：下载包校验失败", errInvalidPet)
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	staging, err := os.MkdirTemp("", "fairyterminal-pet-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	source := filepath.Join(staging, spec.id)
	if err := os.Mkdir(source, 0o700); err != nil {
		return err
	}

	// 只提取官方包声明的固定文件名，并限制解压后的总大小（解压后上限放宽到 2 倍压缩包上限）。
	names := []string{petManifestFile}
	for _, name := range petClipNames {
		names = append(names, name+".webp")
	}
	remaining := spec.maxBytes * 2
	for _, name := range names {
		info, err := fs.Stat(archive, name)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > remaining {
			return fmt.Errorf("%w：下载包包含无效文件 %s", errInvalidPet, name)
		}
		content, err := fs.ReadFile(archive, name)
		if err != nil {
			return err
		}
		remaining -= int64(len(content))
		if err := os.WriteFile(filepath.Join(source, name), content, 0o600); err != nil {
			return err
		}
	}
	_, err = importPetDirectory(source)
	return err
}
