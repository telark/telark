package values

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"

	"github.com/telark/telark/internal/releases"
)

func keyOf(hash string) key {
	sum := sha256.Sum256([]byte(hash))
	return key(sum[:keyBytes])
}

func encode(v *releases.Sealed) ([]byte, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	line := fmt.Appendf(nil, sumFormat, crc32.ChecksumIEEE(body))
	return append(append(line, body...), newline), nil
}

func decode(line []byte) (releases.Sealed, error) {
	var v releases.Sealed
	if len(line) <= sumBytes {
		return v, errLine
	}
	body := bytes.TrimSuffix(line[sumBytes:], []byte{newline})
	if string(line[:sumBytes]) != fmt.Sprintf(sumFormat, crc32.ChecksumIEEE(body)) {
		return v, errLine
	}
	// The error of the decoder could quote the line.
	if json.Unmarshal(body, &v) != nil {
		return releases.Sealed{}, errLine
	}
	return v, nil
}

func erased(line []byte) bool {
	return len(bytes.Trim(line, blank+string(newline))) == none
}

// eachLine returns the size of the whole lines: what follows them was cut off by a crash.
func eachLine(r io.Reader, fn func(offset int64, line []byte) error) (int64, error) {
	lines := bufio.NewReaderSize(r, readBuffer)
	var offset int64
	for {
		line, err := lines.ReadBytes(newline)
		if errors.Is(err, io.EOF) {
			return offset, nil
		}
		if err != nil {
			return offset, err
		}
		if err := fn(offset, line); err != nil {
			return offset, err
		}
		offset += int64(len(line))
	}
}

// Blanked in place, a value goes even on a full disk, and no other line moves.
func wipe(f *os.File, offset int64, line []byte) error {
	_, err := f.WriteAt(bytes.Repeat([]byte(blank), len(line)-one), offset)
	return err
}
