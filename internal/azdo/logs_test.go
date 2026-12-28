package azdo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"
)

func TestTailText(t *testing.T) {
	long := strings.Repeat("line\n", 100000) + "error: boom\n"
	cases := []struct {
		name, in    string
		lines, max  int
		want        string
		wantOmitted bool
	}{
		{"whole log fits", "a\nb\n", 10, 100, "a\nb\n", false},
		{"exactly all lines", "a\nb\n", 2, 100, "a\nb\n", false},
		{"last line", "a\nb\nc\n", 1, 100, "c\n", true},
		{"no final newline", "a\nb\nc", 2, 100, "b\nc", true},
		{"byte cap starts on a line", "aaaa\nbbbb\ncccc\n", 10, 12, "bbbb\ncccc\n", true},
		{"byte cap on the boundary", "aaaa\nbbbb\ncccc\n", 10, 10, "bbbb\ncccc\n", true},
		{"one huge line", "abcdefgh", 1, 3, "fgh", true},
		{"cut inside a rune", "aşşş", 1, 3, "ş", true},
		{"error at the end of a long log", long, 2, 1024, "line\nerror: boom\n", true},
		{"empty", "", 5, 10, "", false},
	}
	for _, tc := range cases {
		// HalfReader makes the reads uneven, as a network body would.
		got, omitted, err := tailText(iotest.HalfReader(strings.NewReader(tc.in)), tc.lines, tc.max)
		if err != nil || got != tc.want || omitted != tc.wantOmitted || !utf8.ValidString(got) {
			t.Errorf("%s: got %q, %v, %v; want %q, %v", tc.name, got, omitted, err, tc.want, tc.wantOmitted)
		}
	}
}

func TestDoTextTruncatesOnUTF8Boundary(t *testing.T) {
	cases := []struct {
		name string
		in   string
		cap  int
		want string
	}{
		{"2-byte rune cut", "abcşz", 4, "abc"},
		{"2-byte rune exact", "abcşz", 5, "abcş"},
		{"4-byte rune cut", "a😀b", 4, "a"},
		{"4-byte rune at start", "😀b", 2, ""},
	}
	for _, tc := range cases {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(tc.in))
		}))
		c := newTestClient(ts)
		c.logMaxBytes = tc.cap
		got, trunc, err := c.GetBuildLog(context.Background(), "P", 1, 1, 0, 0, 0)
		ts.Close()
		if err != nil || !trunc || got != tc.want || !utf8.ValidString(got) {
			t.Errorf("%s: got %q, trunc=%v, err=%v; want %q, true", tc.name, got, trunc, err, tc.want)
		}
	}
}
