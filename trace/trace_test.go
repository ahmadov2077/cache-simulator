package trace

import (
	"slices"
	"strings"
	"testing"
)

// TestParse checks good input: hex formats, comments and blank lines.
func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []uint32
	}{
		{"E1: empty input", "", []uint32{}},
		{"only comments and blank lines", "# comment\n\n   \n# another\n", []uint32{}},
		{"0x prefix", "0x58\n0x68\n", []uint32{0x58, 0x68}},
		{"no prefix and uppercase", "58\n0XFF\nabc\n", []uint32{0x58, 0xFF, 0xABC}},
		{"leading zeros are still hex", "00000040\n", []uint32{0x40}},
		{"inline comment and spaces", "  0x10   # first\n\t0x20\n", []uint32{0x10, 0x20}},
		{"largest 32-bit address", "0xFFFFFFFF\n", []uint32{0xFFFFFFFF}},
		{"Windows line endings", "0x10\r\n0x20\r\n", []uint32{0x10, 0x20}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(tt.input))
			if err != nil {
				t.Fatalf("Parse gave error: %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Parse = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestParseErrors checks that bad lines are rejected and the error names the line.
func TestParseErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		message string // the error must contain this text
	}{
		{"not hex", "0x10\nhello\n", "line 2"},
		{"bad digit", "0x1G\n", "line 1"},
		{"bigger than 32 bits", "0x100000000\n", "line 1"},
		{"negative", "-1\n", "line 1"},
		{"prefix only", "0x\n", "line 1"},
		{"two values on a line", "0x10 0x20\n", "line 1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.input))
			if err == nil {
				t.Fatalf("Parse(%q) gave no error", tt.input)
			}
			if !strings.Contains(err.Error(), tt.message) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tt.message)
			}
		})
	}
}

// TestReadFileMissing checks that a missing file gives an error, not a crash.
func TestReadFileMissing(t *testing.T) {
	_, err := ReadFile("does-not-exist.txt")
	if err == nil {
		t.Error("ReadFile of a missing file gave no error")
	}
}
