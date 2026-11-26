package cache

import "testing"

// newCache builds a cache for a test, or stops the test if the config is wrong.
func newCache(t *testing.T, cfg Config) *Cache {
	t.Helper()
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New(%+v) returned error: %v", cfg, err)
	}
	return c
}

// runTrace sends every address to the cache and returns the outcome of each
// access as text, for example "MMHH" (M = miss, H = hit).
func runTrace(c *Cache, addresses []uint32) string {
	pattern := ""
	for _, addr := range addresses {
		result := c.Access(addr)
		if result.Hit {
			pattern = pattern + "H"
		} else {
			pattern = pattern + "M"
		}
	}
	return pattern
}

// sequentialWords returns n word (4-byte) addresses in order: 0x00, 0x04, 0x08, ...
func sequentialWords(n int) []uint32 {
	addresses := []uint32{}
	for i := 0; i < n; i++ {
		addresses = append(addresses, uint32(i*4))
	}
	return addresses
}

// TestBitCounts checks how many sets and tag/index/offset bits each cache has.
func TestBitCounts(t *testing.T) {
	tests := []struct {
		name       string
		cfg        Config
		numSets    int
		ways       int
		tagBits    uint
		indexBits  uint
		offsetBits uint
	}{
		{"1KB direct-mapped, 16B blocks", Config{1024, 16, 1, PolicyLRU}, 64, 1, 22, 6, 4},
		{"T1: 32B direct-mapped, 4B blocks", Config{32, 4, 1, PolicyLRU}, 8, 1, 27, 3, 2},
		{"64B 2-way, 16B blocks", Config{64, 16, 2, PolicyLRU}, 2, 2, 27, 1, 4},
		{"64B fully associative, 16B blocks", Config{64, 16, 0, PolicyLRU}, 1, 4, 28, 0, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCache(t, tt.cfg)
			if c.NumSets != tt.numSets || c.Ways != tt.ways {
				t.Errorf("sets/ways = %d/%d, want %d/%d", c.NumSets, c.Ways, tt.numSets, tt.ways)
			}
			if c.TagBits != tt.tagBits || c.IndexBits != tt.indexBits || c.OffsetBits != tt.offsetBits {
				t.Errorf("tag/index/offset bits = %d/%d/%d, want %d/%d/%d",
					c.TagBits, c.IndexBits, c.OffsetBits, tt.tagBits, tt.indexBits, tt.offsetBits)
			}
		})
	}
}

// TestSplit checks that addresses are cut into the right tag, index and offset.
func TestSplit(t *testing.T) {
	tests := []struct {
		name   string
		cfg    Config
		addr   uint32
		tag    uint32
		index  uint32
		offset uint32
	}{
		// T1 cache: 27 tag bits | 3 index bits | 2 offset bits
		{"T1 0x58 = 010|110|00", Config{32, 4, 1, PolicyLRU}, 0x58, 2, 6, 0},
		{"T1 0x68 = 011|010|00", Config{32, 4, 1, PolicyLRU}, 0x68, 3, 2, 0},
		{"T1 0x48 = 010|010|00", Config{32, 4, 1, PolicyLRU}, 0x48, 2, 2, 0},
		{"T1 0x5B has offset 3", Config{32, 4, 1, PolicyLRU}, 0x5B, 2, 6, 3},
		// 1 KB cache: 22 tag bits | 6 index bits | 4 offset bits
		{"1KB 0x12345678", Config{1024, 16, 1, PolicyLRU}, 0x12345678, 0x48D15, 39, 8},
		{"1KB highest address", Config{1024, 16, 1, PolicyLRU}, 0xFFFFFFFF, 0x3FFFFF, 63, 15},
		// Fully associative: no index bits, so the index is always 0
		{"full 0x1234", Config{64, 16, 0, PolicyLRU}, 0x1234, 0x123, 0, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCache(t, tt.cfg)
			tag, index, offset := c.Split(tt.addr)
			if tag != tt.tag || index != tt.index || offset != tt.offset {
				t.Errorf("Split(0x%X) = tag 0x%X, index %d, offset %d; want tag 0x%X, index %d, offset %d",
					tt.addr, tag, index, offset, tt.tag, tt.index, tt.offset)
			}
		})
	}
}

// TestAccessSequences runs the test cases from the proposal (section 6 of
// HANDOFF.md) and checks every HIT/MISS and the final counters.
func TestAccessSequences(t *testing.T) {
	tests := []struct {
		name      string
		cfg       Config
		addresses []uint32
		pattern   string // expected H/M for every access ("" = don't check)
		hits      uint64
		misses    uint64
		evictions uint64
	}{
		{
			name:      "T1 textbook example",
			cfg:       Config{32, 4, 1, PolicyLRU},
			addresses: []uint32{0x58, 0x68, 0x58, 0x68, 0x40, 0x0C, 0x40, 0x48},
			pattern:   "MMHHMMHM",
			hits:      3, misses: 5, evictions: 1,
		},
		{
			name:      "same block hits after first miss",
			cfg:       Config{32, 4, 1, PolicyLRU},
			addresses: []uint32{0x58, 0x59, 0x5A, 0x5B},
			pattern:   "MHHH",
			hits:      3, misses: 1, evictions: 0,
		},
		{
			name:      "T2 direct-mapped conflict",
			cfg:       Config{64, 16, 1, PolicyLRU},
			addresses: []uint32{0x00, 0x40, 0x00, 0x40},
			pattern:   "MMMM",
			hits:      0, misses: 4, evictions: 3,
		},
		{
			name:      "T2 with 2-way",
			cfg:       Config{64, 16, 2, PolicyLRU},
			addresses: []uint32{0x00, 0x40, 0x00, 0x40},
			pattern:   "MMHH",
			hits:      2, misses: 2, evictions: 0,
		},
		{
			name:      "T3 sequential 256 words",
			cfg:       Config{1024, 16, 1, PolicyLRU},
			addresses: sequentialWords(256),
			pattern:   "",
			hits:      192, misses: 64, evictions: 0,
		},
		{
			name:      "LRU fully associative",
			cfg:       Config{32, 16, 0, PolicyLRU},
			addresses: []uint32{0x00, 0x10, 0x00, 0x20, 0x00},
			pattern:   "MMHMH",
			hits:      2, misses: 3, evictions: 1,
		},
		{
			name:      "FIFO fully associative",
			cfg:       Config{32, 16, 0, PolicyFIFO},
			addresses: []uint32{0x00, 0x10, 0x00, 0x20, 0x00},
			pattern:   "MMHMM",
			hits:      1, misses: 4, evictions: 2,
		},
		{
			name:      "full cache eviction",
			cfg:       Config{64, 16, 0, PolicyLRU},
			addresses: []uint32{0x00, 0x10, 0x20, 0x30, 0x40, 0x00},
			pattern:   "MMMMMM",
			hits:      0, misses: 6, evictions: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCache(t, tt.cfg)
			pattern := runTrace(c, tt.addresses)

			if tt.pattern != "" && pattern != tt.pattern {
				t.Errorf("pattern = %s, want %s", pattern, tt.pattern)
			}
			s := c.Stats
			if s.Accesses != uint64(len(tt.addresses)) {
				t.Errorf("accesses = %d, want %d", s.Accesses, len(tt.addresses))
			}
			if s.Hits != tt.hits || s.Misses != tt.misses || s.Evictions != tt.evictions {
				t.Errorf("hits/misses/evictions = %d/%d/%d, want %d/%d/%d",
					s.Hits, s.Misses, s.Evictions, tt.hits, tt.misses, tt.evictions)
			}
		})
	}
}

// TestHitRate checks the percentage, including the empty case (E1),
// which must not divide by zero.
func TestHitRate(t *testing.T) {
	tests := []struct {
		name  string
		stats Stats
		hit   float64
		miss  float64
	}{
		{"T1: 3 of 8", Stats{Accesses: 8, Hits: 3, Misses: 5}, 37.5, 62.5},
		{"T3: 192 of 256", Stats{Accesses: 256, Hits: 192, Misses: 64}, 75, 25},
		{"E1: no accesses", Stats{}, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.stats.HitRate() != tt.hit {
				t.Errorf("HitRate() = %v, want %v", tt.stats.HitRate(), tt.hit)
			}
			if tt.stats.MissRate() != tt.miss {
				t.Errorf("MissRate() = %v, want %v", tt.stats.MissRate(), tt.miss)
			}
		})
	}
}

// TestNewErrors checks that bad settings are rejected with a clear message (E2).
func TestNewErrors(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		message string
	}{
		{"E2: cache size 1000", Config{1000, 16, 1, PolicyLRU}, "cache size must be a power of 2"},
		{"cache size 0", Config{0, 16, 1, PolicyLRU}, "cache size must be a power of 2"},
		{"cache size too big", Config{32 * 1024 * 1024, 16, 1, PolicyLRU}, "cache size must be at most 16777216 bytes"},
		{"block size 12", Config{1024, 12, 1, PolicyLRU}, "block size must be a power of 2"},
		{"block bigger than cache", Config{16, 32, 1, PolicyLRU}, "block size cannot be larger than the cache size"},
		{"3-way", Config{1024, 16, 3, PolicyLRU}, "associativity must be a power of 2 (or full)"},
		{"too many ways", Config{64, 16, 8, PolicyLRU}, "associativity 8 is too big: the cache only has 4 lines"},
		{"unknown policy", Config{1024, 16, 1, "random"}, `policy must be "lru" or "fifo"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(tt.cfg)
			if err == nil {
				t.Fatalf("New(%+v) gave no error, want %q", tt.cfg, tt.message)
			}
			if err.Error() != tt.message {
				t.Errorf("error = %q, want %q", err.Error(), tt.message)
			}
		})
	}
}
