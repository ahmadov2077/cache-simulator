// sweep.go runs the same trace through many cache settings, changing one
// setting at a time (cache size, block size or associativity). The results
// are printed as a table and can be saved as CSV to draw graphs in
// Excel / Google Sheets.
package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"cachesim/cache"
)

// The values each sweep tries. They are all powers of 2.
const (
	sweepMinCacheSize = 64        // 64 B
	sweepMaxCacheSize = 64 * 1024 // 64 KB
	sweepMinBlockSize = 4         // 1 word
	sweepMaxBlockSize = 256       // 64 words
)

// sweepRow holds the result of running the trace with one cache setting.
type sweepRow struct {
	CacheSize int
	BlockSize int
	Ways      int    // lines per set (the real number, also for "full")
	Sets      int    // number of sets
	Mapping   string // for example "direct-mapped" or "2-way set-associative"
	Policy    string
	Stats     cache.Stats
}

// runSweep runs the whole sweep: it builds the list of settings, simulates
// each one, prints a table and, if csvPath is not empty, writes a CSV file.
func runSweep(kind string, base cache.Config, addresses []uint32, csvPath string) error {
	configs, err := sweepConfigs(kind, base)
	if err != nil {
		return err
	}

	rows := simulateAll(configs, addresses)
	printSweepTable(kind, rows)

	if csvPath != "" {
		err = writeCSVFile(csvPath, rows)
		if err != nil {
			return err
		}
		fmt.Println()
		fmt.Printf("wrote %d rows to %s\n", len(rows), csvPath)
	}
	return nil
}

// sweepConfigs returns the list of cache settings for one sweep.
// Only one setting changes; the others come from base (the normal flags).
//
//	"size"  -> cache size 64 B, 128 B, ... 64 KB
//	"block" -> block size 4 B, 8 B, ... 256 B
//	"assoc" -> 1 way, 2 ways, 4 ways, ... up to fully associative
func sweepConfigs(kind string, base cache.Config) ([]cache.Config, error) {
	configs := []cache.Config{}

	switch kind {
	case "size":
		for size := sweepMinCacheSize; size <= sweepMaxCacheSize; size = size * 2 {
			cfg := base // a copy of base
			cfg.CacheSize = size
			configs = append(configs, cfg)
		}

	case "block":
		for block := sweepMinBlockSize; block <= sweepMaxBlockSize; block = block * 2 {
			cfg := base
			cfg.BlockSize = block
			configs = append(configs, cfg)
		}

	case "assoc":
		// The biggest number of ways is "all lines in one set" (fully associative).
		numLines := base.CacheSize / base.BlockSize
		for ways := 1; ways <= numLines; ways = ways * 2 {
			cfg := base
			cfg.Ways = ways
			configs = append(configs, cfg)
		}

	default:
		return nil, errors.New(`sweep must be "size", "block" or "assoc"`)
	}

	return configs, nil
}

// simulateAll runs the addresses through a new, empty cache for every
// setting and collects the results. Settings that are not possible (for
// example a block bigger than the cache) are skipped.
func simulateAll(configs []cache.Config, addresses []uint32) []sweepRow {
	rows := []sweepRow{}

	for _, cfg := range configs {
		c, err := cache.New(cfg)
		if err != nil {
			continue // this setting is not possible, skip it
		}

		for _, addr := range addresses {
			c.Access(addr)
		}

		row := sweepRow{
			CacheSize: cfg.CacheSize,
			BlockSize: cfg.BlockSize,
			Ways:      c.Ways,
			Sets:      c.NumSets,
			Mapping:   mappingName(c),
			Policy:    c.Policy,
			Stats:     c.Stats,
		}
		rows = append(rows, row)
	}

	return rows
}

// printSweepTable prints the sweep results as a readable table.
func printSweepTable(kind string, rows []sweepRow) {
	fmt.Printf("Sweep over %s\n", sweepTitle(kind))
	fmt.Println()
	fmt.Printf("%10s  %10s  %-30s  %6s  %8s  %8s  %8s\n",
		"Cache (B)", "Block (B)", "Mapping", "Policy", "Accesses", "Misses", "Hit rate")

	for _, row := range rows {
		fmt.Printf("%10d  %10d  %-30s  %6s  %8d  %8d  %7.2f%%\n",
			row.CacheSize, row.BlockSize, row.Mapping, strings.ToUpper(row.Policy),
			row.Stats.Accesses, row.Stats.Misses, row.Stats.HitRate())
	}
}

// sweepTitle returns a readable name for the setting a sweep changes.
func sweepTitle(kind string) string {
	if kind == "size" {
		return "cache size"
	}
	if kind == "block" {
		return "block size"
	}
	return "associativity"
}

// writeCSVFile creates (or replaces) the file at path and writes the rows to it.
func writeCSVFile(path string, rows []sweepRow) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}

	err = writeCSV(file, rows)
	if err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// writeCSV writes a header line and then one line per row, for example:
//
//	cache_size,block_size,ways,sets,mapping,policy,accesses,hits,misses,evictions,hit_rate
//	1024,16,1,64,direct-mapped,lru,256,192,64,0,75.00
func writeCSV(w io.Writer, rows []sweepRow) error {
	writer := csv.NewWriter(w)

	header := []string{
		"cache_size", "block_size", "ways", "sets", "mapping", "policy",
		"accesses", "hits", "misses", "evictions", "hit_rate",
	}
	writer.Write(header)

	for _, row := range rows {
		record := []string{
			strconv.Itoa(row.CacheSize),
			strconv.Itoa(row.BlockSize),
			strconv.Itoa(row.Ways),
			strconv.Itoa(row.Sets),
			row.Mapping,
			row.Policy,
			strconv.FormatUint(row.Stats.Accesses, 10),
			strconv.FormatUint(row.Stats.Hits, 10),
			strconv.FormatUint(row.Stats.Misses, 10),
			strconv.FormatUint(row.Stats.Evictions, 10),
			fmt.Sprintf("%.2f", row.Stats.HitRate()),
		}
		writer.Write(record)
	}

	// The writer keeps lines in memory; Flush sends them to w.
	// Error reports any problem from Write or Flush.
	writer.Flush()
	return writer.Error()
}
