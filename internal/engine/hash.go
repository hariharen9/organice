package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

const partialChunkSize = 64 * 1024 // 64 KiB head + 64 KiB tail

// HashFile computes the full streaming SHA-256 hex digest of path.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// PartialHash computes a fast fingerprint from file size + first 64 KiB + last 64 KiB.
// Used as a cheap pre-filter before computing the full SHA-256 on same-size candidates.
func PartialHash(path string, size int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%d|", size)

	if size <= partialChunkSize*2 {
		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
		return hex.EncodeToString(h.Sum(nil)), nil
	}

	buf := make([]byte, partialChunkSize)
	if _, err := io.ReadFull(f, buf); err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	h.Write(buf)

	if _, err := f.Seek(size-partialChunkSize, io.SeekStart); err != nil {
		return "", err
	}
	if _, err := io.ReadFull(f, buf); err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	h.Write(buf)

	return hex.EncodeToString(h.Sum(nil)), nil
}
