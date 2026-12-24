package parser

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func scanAll(t *testing.T, r io.Reader) []string {
	t.Helper()
	sc := NewScanner(r)
	var lines []string
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan stopped after %d line(s): %v", len(lines), err)
	}
	return lines
}

func TestNewScannerCutsAnOverLongLineAndReadsOn(t *testing.T) {
	for _, tc := range []struct {
		name string
		size int
		want int
	}{
		{name: "one below the cap", size: MaxLineBytes - 1, want: MaxLineBytes - 1},
		{name: "at the cap", size: MaxLineBytes, want: MaxLineBytes - 1},
		{name: "one above the cap", size: MaxLineBytes + 1, want: MaxLineBytes - 1},
		{name: "twice the cap", size: 2 * MaxLineBytes, want: MaxLineBytes - 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			long := strings.Repeat("x", tc.size)
			lines := scanAll(t, strings.NewReader("before\n"+long+"\nafter\n"))
			if len(lines) != 3 {
				t.Fatalf("got %d lines, want 3", len(lines))
			}
			if lines[0] != "before" || lines[2] != "after" {
				t.Fatalf("neighbours = %q, %q, want before, after", lines[0], lines[2])
			}
			if len(lines[1]) != tc.want {
				t.Fatalf("long line arrived with %d bytes, want %d", len(lines[1]), tc.want)
			}
		})
	}
}

func TestLineCutter(t *testing.T) {
	const limit = 4
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "below the limit", in: "abc\nd\n", want: "abc\nd\n"},
		{name: "at the limit", in: "abcd\ne\n", want: "abcd\ne\n"},
		{name: "above the limit", in: "abcde\nf\n", want: "abcd\nf\n"},
		{name: "long last line without a newline", in: "a\nbcdefgh", want: "a\nbcde"},
		{name: "several long lines in a row", in: "abcdef\nghijkl\nmnopqr\ns\n", want: "abcd\nghij\nmnop\ns\n"},
		{name: "blank lines keep their place", in: "\n\nabcdef\n\n", want: "\n\nabcd\n\n"},
		{name: "crlf within the limit", in: "abc\r\nd\r\n", want: "abc\r\nd\r\n"},
		{name: "crlf where only the carriage return overruns", in: "abcd\r\ne\r\n", want: "abcd\ne\r\n"},
		{name: "crlf on a long line", in: "abcdef\r\ng\r\n", want: "abcd\ng\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for name, r := range map[string]io.Reader{
				"whole":         strings.NewReader(tc.in),
				"byte by byte":  iotest.OneByteReader(strings.NewReader(tc.in)),
				"data with EOF": iotest.DataErrReader(strings.NewReader(tc.in)),
			} {
				got, err := io.ReadAll(&lineCutter{r: r, limit: limit})
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if string(got) != tc.want {
					t.Errorf("%s: got %q, want %q", name, got, tc.want)
				}
			}
		})
	}
}

func TestNewScannerDropsCarriageReturnsAroundALongLine(t *testing.T) {
	long := strings.Repeat("x", MaxLineBytes)
	lines := scanAll(t, strings.NewReader("a\r\n"+long+"\r\nb\r\n"))
	if want := []string{"a", long[:MaxLineBytes-1], "b"}; !slices.Equal(lines, want) {
		t.Fatalf("got %d lines, want the long one cut and its neighbours intact", len(lines))
	}
}

type stalledReader struct{}

func (stalledReader) Read([]byte) (int, error) { return 0, nil }

func TestNewScannerGivesUpOnAReaderThatMakesNoProgress(t *testing.T) {
	sc := NewScanner(stalledReader{})
	if sc.Scan() || !errors.Is(sc.Err(), io.ErrNoProgress) {
		t.Fatalf("Err() = %v, want io.ErrNoProgress", sc.Err())
	}
}

func TestNewScannerStillReportsAReadError(t *testing.T) {
	broken := errors.New("disk gone")
	sc := NewScanner(io.MultiReader(strings.NewReader("a\n"), iotest.ErrReader(broken)))
	for sc.Scan() {
		continue
	}
	if err := sc.Err(); !errors.Is(err, broken) {
		t.Fatalf("Err() = %v, want the reader's own error", err)
	}
}
