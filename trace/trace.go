// Package trace reads memory address traces.
//
// A trace is a plain text file with one hex address per line:
//
//	# this is a comment
//	0x00000058
//	0x68        # comments can also follow an address
//
// Blank lines and everything after '#' are ignored.
package trace

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// ReadFile opens the trace file at path and returns its addresses in order.
func ReadFile(path string) ([]uint32, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return Parse(file)
}

// Parse reads addresses from r, one per line, and returns them in order.
// An empty input gives an empty list (not an error).
// A bad line gives an error that says which line is wrong.
func Parse(r io.Reader) ([]uint32, error) {
	addresses := []uint32{}
	scanner := bufio.NewScanner(r)
	lineNumber := 0

	for scanner.Scan() {
		lineNumber++

		text := cleanLine(scanner.Text())
		if text == "" {
			continue // blank line or comment only
		}

		addr, err := parseAddress(text)
		if err != nil {
			return nil, fmt.Errorf("line %d: %v", lineNumber, err)
		}
		addresses = append(addresses, addr)
	}

	err := scanner.Err()
	if err != nil {
		return nil, err
	}
	return addresses, nil
}

// cleanLine removes a '#' comment and the spaces around the text.
// It returns "" for a line that has no address.
func cleanLine(line string) string {
	commentStart := strings.Index(line, "#")
	if commentStart >= 0 {
		line = line[:commentStart]
	}
	return strings.TrimSpace(line)
}

// parseAddress turns hex text such as "0x58", "0X58" or "58" into a number.
// The value must fit in 32 bits.
func parseAddress(text string) (uint32, error) {
	digits := text
	if strings.HasPrefix(digits, "0x") || strings.HasPrefix(digits, "0X") {
		digits = digits[2:]
	}

	// Base 16 = hex. Bit size 32 rejects values above 0xFFFFFFFF.
	value, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid address %q (expected a 32-bit hex number like 0x1F)", text)
	}
	return uint32(value), nil
}
