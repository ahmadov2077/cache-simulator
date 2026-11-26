// Command cachesim simulates a CPU cache on a trace of memory addresses and
// prints how many accesses were hits and misses.
//
// Usage (flags must come before the trace file):
//
//	go run . [flags] tracefile
//	go run . -size 32 -block 4 -assoc 1 -v traces/t1.txt
//	go run . -sweep size -csv results/size.csv traces/loop.txt
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"cachesim/cache"
	"cachesim/trace"
)

func main() {
	// 1. Read the settings from the command line.
	var cacheSize int
	var blockSize int
	var assocText string
	var policy string
	var verbose bool
	var sweepKind string
	var csvPath string

	flag.IntVar(&cacheSize, "size", 1024, "cache size in bytes (power of 2)")
	flag.IntVar(&blockSize, "block", 16, "block size in bytes (power of 2)")
	flag.StringVar(&assocText, "assoc", "1", `lines per set: 1 (direct-mapped), 2, 4, ... or "full"`)
	flag.StringVar(&policy, "policy", "lru", `replacement policy: "lru" or "fifo"`)
	flag.BoolVar(&verbose, "v", false, "verbose: print the details of every access")
	flag.StringVar(&sweepKind, "sweep", "", `run many settings, changing one: "size", "block" or "assoc"`)
	flag.StringVar(&csvPath, "csv", "", "with -sweep: also save the results to this CSV file")
	flag.Usage = printUsage
	flag.Parse()

	if flag.NArg() != 1 {
		printUsage()
		os.Exit(1)
	}
	tracePath := flag.Arg(0)

	if csvPath != "" && sweepKind == "" {
		exitWithError(errors.New("-csv only works together with -sweep"))
	}

	// 2. Build the cache. cache.New checks that the settings make sense.
	ways, err := parseAssoc(assocText)
	if err != nil {
		exitWithError(err)
	}

	config := cache.Config{
		CacheSize: cacheSize,
		BlockSize: blockSize,
		Ways:      ways,
		Policy:    strings.ToLower(policy),
	}
	c, err := cache.New(config)
	if err != nil {
		exitWithError(err)
	}

	// 3. Read all addresses from the trace file.
	addresses, err := trace.ReadFile(tracePath)
	if err != nil {
		exitWithError(err)
	}

	// 4a. Sweep mode: run the trace with many settings and print a table.
	if sweepKind != "" {
		err = runSweep(strings.ToLower(sweepKind), config, addresses, csvPath)
		if err != nil {
			exitWithError(err)
		}
		return
	}

	// 4b. Normal mode: send every address to the cache, in order, and print the results.
	printConfig(c, cacheSize, blockSize)

	if verbose {
		printAccessHeader()
	}
	for i, addr := range addresses {
		result := c.Access(addr)
		if verbose {
			printAccess(c, i+1, result)
		}
	}

	if len(addresses) == 0 {
		fmt.Println()
		fmt.Println("no addresses in trace file, nothing to simulate")
	}
	printStats(c.Stats)
}

// parseAssoc turns the -assoc text into a number of ways (lines per set).
// "full" means fully associative, which the cache package writes as 0.
func parseAssoc(text string) (int, error) {
	if strings.ToLower(text) == "full" {
		return 0, nil
	}

	ways, err := strconv.Atoi(text)
	if err != nil || ways < 1 {
		return 0, errors.New(`associativity must be a positive number or "full"`)
	}
	return ways, nil
}

// printUsage explains how to run the program.
func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage: cachesim [flags] tracefile")
	fmt.Fprintln(os.Stderr, "Flags must come before the trace file.")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "Flags:")
	flag.PrintDefaults()
}

// exitWithError prints the error and stops the program with exit code 1.
func exitWithError(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

// printConfig prints the cache settings and how an address is split.
func printConfig(c *cache.Cache, cacheSize int, blockSize int) {
	fmt.Println("Cache configuration")
	fmt.Printf("  Cache size:     %d bytes\n", cacheSize)
	fmt.Printf("  Block size:     %d bytes\n", blockSize)
	fmt.Printf("  Mapping:        %s\n", mappingName(c))
	fmt.Printf("  Sets:           %d\n", c.NumSets)
	fmt.Printf("  Lines per set:  %d\n", c.Ways)
	fmt.Printf("  Address split:  %d tag bits | %d index bits | %d offset bits\n",
		c.TagBits, c.IndexBits, c.OffsetBits)
	fmt.Printf("  Policy:         %s\n", strings.ToUpper(c.Policy))
}

// mappingName returns a readable name for the mapping type of the cache.
func mappingName(c *cache.Cache) string {
	if c.Ways == 1 {
		return "direct-mapped"
	}
	if c.NumSets == 1 {
		return fmt.Sprintf("fully associative (%d ways)", c.Ways)
	}
	return fmt.Sprintf("%d-way set-associative", c.Ways)
}

// printAccessHeader prints the column titles for the verbose table.
func printAccessHeader() {
	fmt.Println()
	fmt.Printf("%5s  %-10s  %-10s  %5s  %6s  %-26s  %s\n",
		"#", "Address", "Tag", "Index", "Offset", "Result", "Binary (tag | index | offset)")
}

// printAccess prints one row of the verbose table: the address, its fields,
// and whether it was a HIT or a MISS.
func printAccess(c *cache.Cache, number int, r cache.Result) {
	outcome := "HIT"
	if !r.Hit {
		outcome = "MISS"
		if r.Evicted {
			outcome = fmt.Sprintf("MISS (evict tag 0x%X)", r.EvictedTag)
		}
	}

	binary := toBinary(r.Tag, c.TagBits) + " | " +
		toBinary(r.Index, c.IndexBits) + " | " +
		toBinary(r.Offset, c.OffsetBits)

	tagText := fmt.Sprintf("0x%X", r.Tag)

	fmt.Printf("%5d  0x%08X  %-10s  %5d  %6d  %-26s  %s\n",
		number, r.Address, tagText, r.Index, r.Offset, outcome, binary)
}

// toBinary writes the lowest `width` bits of value as 0s and 1s,
// for example toBinary(6, 3) = "110". A field with 0 bits is shown as "-".
func toBinary(value uint32, width uint) string {
	if width == 0 {
		return "-"
	}

	text := ""
	// Go from the highest bit down to bit 0.
	for i := int(width) - 1; i >= 0; i-- {
		bit := (value >> i) & 1
		if bit == 1 {
			text = text + "1"
		} else {
			text = text + "0"
		}
	}
	return text
}

// printStats prints the final totals of the simulation.
func printStats(s cache.Stats) {
	fmt.Println()
	fmt.Println("Results")
	fmt.Printf("  Accesses:   %d\n", s.Accesses)
	fmt.Printf("  Hits:       %d\n", s.Hits)
	fmt.Printf("  Misses:     %d\n", s.Misses)
	fmt.Printf("  Evictions:  %d\n", s.Evictions)
	fmt.Printf("  Hit rate:   %.2f%%\n", s.HitRate())
	fmt.Printf("  Miss rate:  %.2f%%\n", s.MissRate())
}
