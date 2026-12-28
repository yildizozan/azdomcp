package azdo

import (
	"bytes"
	"fmt"
	"io"
	"unicode/utf8"
)

// tailText returns the last lines of r within maxBytes, starting at a line
// boundary unless one line alone is longer than that. The bool reports whether
// earlier text was left out. It holds about 2*maxBytes, however long r is.
func tailText(r io.Reader, lines, maxBytes int) (string, bool, error) {
	// keep includes the byte before the window, to tell whether it starts a line.
	keep := maxBytes + 1
	var buf []byte
	chunk := make([]byte, 32<<10)
	for {
		n, err := r.Read(chunk)
		buf = append(buf, chunk[:n]...)
		if len(buf) > 2*keep {
			buf = append(buf[:0], buf[len(buf)-keep:]...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", false, fmt.Errorf("read log: %w", err)
		}
	}

	omitted := false
	if len(buf) > maxBytes {
		omitted = true
		start := len(buf) - maxBytes
		if buf[start-1] != '\n' {
			if i := bytes.IndexByte(buf[start:], '\n'); i >= 0 && start+i+1 < len(buf) {
				start += i + 1
			} else {
				for start < len(buf) && !utf8.RuneStart(buf[start]) {
					start++
				}
			}
		}
		buf = buf[start:]
	}

	// Walk back over the requested number of line breaks; a final one ends the
	// last line and does not count.
	end := len(bytes.TrimSuffix(buf, []byte("\n")))
	for ; lines > 0; lines-- {
		end = bytes.LastIndexByte(buf[:end], '\n')
		if end < 0 {
			return string(buf), omitted, nil
		}
	}
	return string(buf[end+1:]), true, nil
}
