package main

import (
	"strings"
	"testing"

	"cachesim/cache"
	"cachesim/trace"
)

// baseConfig is the default setting used by the sweep tests:
// 1 KB, 16 B blocks, direct-mapped, LRU.
var baseConfig = cache.Config{CacheSize: 1024, BlockSize: 16, Ways: 1, Policy: cache.PolicyLRU}

// TestSweepConfigs checks which values each sweep tries.
func TestSweepConfigs(t *testing.T) {
	// Cache size: 64, 128, ... 65536 = 11 values, block size stays 16.
	configs, err := sweepConfigs("size", baseConfig)
	if err != nil {
		t.Fatal(err)
	}
	if len(configs) != 11 || configs[0].CacheSize != 64 || configs[10].CacheSize != 65536 {
		t.Errorf("size sweep: got %d configs from %d to %d, want 11 from 64 to 65536",
			len(configs), configs[0].CacheSize, configs[len(configs)-1].CacheSize)
	}
	if configs[3].BlockSize != 16 {
		t.Errorf("size sweep changed the block size to %d", configs[3].BlockSize)
	}

	// Block size: 4, 8, ... 256 = 7 values.
	configs, err = sweepConfigs("block", baseConfig)
	if err != nil {
		t.Fatal(err)
	}
	if len(configs) != 7 || configs[0].BlockSize != 4 || configs[6].BlockSize != 256 {
		t.Errorf("block sweep: got %d configs, want 7 from 4 to 256", len(configs))
	}

	// Associativity: 1 KB / 16 B = 64 lines -> 1, 2, 4, 8, 16, 32, 64 ways = 7 values.
	configs, err = sweepConfigs("assoc", baseConfig)
	if err != nil {
		t.Fatal(err)
	}
	if len(configs) != 7 || configs[0].Ways != 1 || configs[6].Ways != 64 {
		t.Errorf("assoc sweep: got %d configs, want 7 from 1 to 64 ways", len(configs))
	}

	// Unknown sweep name.
	_, err = sweepConfigs("colour", baseConfig)
	if err == nil {
		t.Error("unknown sweep gave no error")
	}
}

// TestSimulateAllSkipsBadSettings checks that impossible settings are skipped:
// with a 64 B cache, blocks of 128 B and 256 B do not fit.
func TestSimulateAllSkipsBadSettings(t *testing.T) {
	small := cache.Config{CacheSize: 64, BlockSize: 16, Ways: 1, Policy: cache.PolicyLRU}
	configs, err := sweepConfigs("block", small)
	if err != nil {
		t.Fatal(err)
	}

	rows := simulateAll(configs, []uint32{0x00, 0x04})
	if len(rows) != 5 { // 4, 8, 16, 32, 64
		t.Errorf("got %d rows, want 5", len(rows))
	}
}

// TestSweepTraces checks the hit rates of the sweep traces, worked out by hand.
func TestSweepTraces(t *testing.T) {
	// loop.txt: a 4 KB array read 4 times (4096 accesses).
	//   cache < 4 KB : the array never fits, only spatial locality -> 75%
	//   cache >= 4 KB: only the first pass misses (256 misses) -> 93.75%
	addresses, err := trace.ReadFile("traces/loop.txt")
	if err != nil {
		t.Fatal(err)
	}
	configs, _ := sweepConfigs("size", baseConfig)
	rows := simulateAll(configs, addresses)
	for _, row := range rows {
		want := 75.0
		if row.CacheSize >= 4096 {
			want = 93.75
		}
		if row.Stats.HitRate() != want {
			t.Errorf("loop, cache %d B: hit rate %.2f%%, want %.2f%%", row.CacheSize, row.Stats.HitRate(), want)
		}
	}

	// two_arrays.txt: a[i] and b[i] map to the same set.
	//   direct-mapped: they always evict each other -> 0%
	//   2 ways or more: per block 2 misses then 6 hits -> 75%
	addresses, err = trace.ReadFile("traces/two_arrays.txt")
	if err != nil {
		t.Fatal(err)
	}
	configs, _ = sweepConfigs("assoc", baseConfig)
	rows = simulateAll(configs, addresses)
	for _, row := range rows {
		want := 75.0
		if row.Ways == 1 {
			want = 0
		}
		if row.Stats.HitRate() != want {
			t.Errorf("two arrays, %d ways: hit rate %.2f%%, want %.2f%%", row.Ways, row.Stats.HitRate(), want)
		}
	}
}

// TestWriteCSV checks the exact CSV text for one row.
func TestWriteCSV(t *testing.T) {
	rows := []sweepRow{
		{
			CacheSize: 1024, BlockSize: 16, Ways: 1, Sets: 64,
			Mapping: "direct-mapped", Policy: "lru",
			Stats: cache.Stats{Accesses: 256, Hits: 192, Misses: 64, Evictions: 0},
		},
	}

	var output strings.Builder
	err := writeCSV(&output, rows)
	if err != nil {
		t.Fatal(err)
	}

	want := "cache_size,block_size,ways,sets,mapping,policy,accesses,hits,misses,evictions,hit_rate\n" +
		"1024,16,1,64,direct-mapped,lru,256,192,64,0,75.00\n"
	if output.String() != want {
		t.Errorf("CSV =\n%s\nwant\n%s", output.String(), want)
	}
}
