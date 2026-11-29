package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"

	"github.com/vivaui/viva/tools/winres"
	"todox/internal/desktop"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: package <TodoX.exe>")
		os.Exit(2)
	}
	if err := packageExecutable(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func packageExecutable(path string) error {
	icon, err := encodeIcon()
	if err != nil {
		return err
	}
	exe, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	exe, err = winres.Patch(exe, icon, winres.Info{Name: "TodoX", Description: "TodoX", File: "TodoX.exe"})
	if err != nil {
		return err
	}
	return os.WriteFile(path, exe, 0755)
}

func encodeIcon() ([]byte, error) {
	sizes := [...]int{16, 24, 32, 48, 64, 256}
	icon := []byte{0, 0, 1, 0, byte(len(sizes)), 0}
	var images bytes.Buffer
	for _, size := range sizes {
		artwork := &image.NRGBA{Pix: desktop.Icon(size, false), Stride: size * 4, Rect: image.Rect(0, 0, size, size)}
		start := images.Len()
		if err := png.Encode(&images, artwork); err != nil {
			return nil, err
		}
		// The ICO directory represents 256 px with zero.
		icon = append(icon, byte(size), byte(size), 0, 0, 1, 0, 32, 0)
		icon = binary.LittleEndian.AppendUint32(icon, uint32(images.Len()-start))
		icon = binary.LittleEndian.AppendUint32(icon, uint32(6+16*len(sizes)+start))
	}
	return append(icon, images.Bytes()...), nil
}
