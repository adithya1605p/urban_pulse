package main

import (
	"archive/zip"
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: packlambda <linux-bootstrap> <archive.zip>")
		os.Exit(2)
	}
	if err := pack(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func pack(inputPath, outputPath string) error {
	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer input.Close()
	binary, err := elf.NewFile(input)
	if err != nil {
		return fmt.Errorf("Lambda bootstrap must be a Linux executable: %w", err)
	}
	if (binary.Type != elf.ET_EXEC && binary.Type != elf.ET_DYN) ||
		(binary.Machine != elf.EM_X86_64 && binary.Machine != elf.EM_AARCH64) {
		return errors.New("Lambda bootstrap must target Linux amd64 or arm64")
	}

	tmp, err := os.CreateTemp(filepath.Dir(outputPath), ".lambda-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	archive := zip.NewWriter(tmp)
	header := &zip.FileHeader{Name: "bootstrap", Method: zip.Deflate}
	header.SetMode(0o755)
	header.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
	entry, err := archive.CreateHeader(header)
	if err != nil {
		return err
	}
	if _, err := io.Copy(entry, input); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), outputPath)
}
