// Package cache simulates a CPU cache.
//
// The simulator does not store any real data. For every line it only keeps
// a valid bit and a tag, because that is all we need to decide whether an
// access is a HIT or a MISS.
//
// One code path handles every mapping type:
//
//	direct-mapped      = 1 line per set (Ways = 1)
//	N-way set-assoc.   = N lines per set (Ways = N)
//	fully associative  = 1 set that holds every line (Ways = 0 in Config)
package cache

import (
	"errors"
	"fmt"
)

// Replacement policies. They decide which line to throw out (evict) when a
// new block must go into a set that is already full.
const (
	PolicyLRU  = "lru"  // evict the line that was used longest ago
	PolicyFIFO = "fifo" // evict the line that was loaded first
)

// maxCacheSize keeps the simulation small enough to fit in memory and makes
// sure the tag, index and offset bits always fit in a 32-bit address.
const maxCacheSize = 16 * 1024 * 1024 // 16 MB

// Config holds the settings the user chooses for the cache.
type Config struct {
	CacheSize int    // total cache size in bytes (power of 2)
	BlockSize int    // size of one block in bytes (power of 2)
	Ways      int    // lines per set: 1 = direct-mapped, 0 = fully associative
	Policy    string // PolicyLRU or PolicyFIFO
}

// Line is one cache line. It remembers which block is stored in it and when
// it was used, but not the data itself.
type Line struct {
	Valid    bool   // false until a block is loaded into this line
	Tag      uint32 // tag of the block stored here
	LastUsed uint64 // clock time of the last access to this line (for LRU)
	LoadedAt uint64 // clock time when the block was loaded (for FIFO)
}

// Stats counts what happened during the simulation.
type Stats struct {
	Accesses  uint64 // total number of addresses processed
	Hits      uint64 // accesses whose block was already in the cache
	Misses    uint64 // accesses whose block had to be loaded
	Evictions uint64 // misses that had to throw out a valid block
}

// Result describes what happened during one access.
// main.go uses it to print the verbose output.
type Result struct {
	Address    uint32 // the address that was accessed
	Tag        uint32 // tag field of the address
	Index      uint32 // index field of the address (which set)
	Offset     uint32 // offset field of the address (which byte in the block)
	Hit        bool   // true = HIT, false = MISS
	Evicted    bool   // true if a valid block was thrown out to make room
	EvictedTag uint32 // tag of the block that was thrown out (if Evicted)
}

// Cache is the simulated cache.
type Cache struct {
	Sets    [][]Line // Sets[index] is one set; every set has Ways lines
	NumSets int      // number of sets
	Ways    int      // number of lines in each set
	Policy  string   // replacement policy (PolicyLRU or PolicyFIFO)

	OffsetBits uint // low bits: which byte inside the block
	IndexBits  uint // middle bits: which set
	TagBits    uint // high bits: stored in the line to identify the block

	Stats Stats // hit / miss counters

	clock uint64 // goes up by 1 on every access; used as a timestamp
}

// New checks the settings and builds an empty cache.
// It returns an error if the settings are not valid.
func New(cfg Config) (*Cache, error) {
	err := validate(cfg)
	if err != nil {
		return nil, err
	}

	// How many lines fit in the cache, and how they are grouped into sets.
	numLines := cfg.CacheSize / cfg.BlockSize
	ways := cfg.Ways
	if ways == 0 {
		// Fully associative: one single set that holds every line.
		ways = numLines
	}
	numSets := numLines / ways

	c := &Cache{
		NumSets: numSets,
		Ways:    ways,
		Policy:  cfg.Policy,
	}

	// Work out how many address bits each field uses.
	c.OffsetBits = log2(cfg.BlockSize)
	c.IndexBits = log2(numSets)
	c.TagBits = 32 - c.IndexBits - c.OffsetBits

	// Make the sets. Every new line has Valid = false, so the cache starts empty.
	c.Sets = make([][]Line, numSets)
	for i := 0; i < numSets; i++ {
		c.Sets[i] = make([]Line, ways)
	}

	return c, nil
}

// validate returns an error that explains the first setting that is wrong,
// or nil if all settings are fine.
func validate(cfg Config) error {
	if !isPowerOfTwo(cfg.CacheSize) {
		return errors.New("cache size must be a power of 2")
	}
	if cfg.CacheSize > maxCacheSize {
		return fmt.Errorf("cache size must be at most %d bytes", maxCacheSize)
	}
	if !isPowerOfTwo(cfg.BlockSize) {
		return errors.New("block size must be a power of 2")
	}
	if cfg.BlockSize > cfg.CacheSize {
		return errors.New("block size cannot be larger than the cache size")
	}

	// Ways = 0 means fully associative, which always fits.
	if cfg.Ways != 0 {
		numLines := cfg.CacheSize / cfg.BlockSize
		if !isPowerOfTwo(cfg.Ways) {
			return errors.New("associativity must be a power of 2 (or full)")
		}
		if cfg.Ways > numLines {
			return fmt.Errorf("associativity %d is too big: the cache only has %d lines", cfg.Ways, numLines)
		}
	}

	if cfg.Policy != PolicyLRU && cfg.Policy != PolicyFIFO {
		return errors.New(`policy must be "lru" or "fifo"`)
	}
	return nil
}

// Split cuts a 32-bit address into its three fields and returns them in
// the order tag, index, offset:
//
//	| tag (TagBits) | index (IndexBits) | offset (OffsetBits) |
func (c *Cache) Split(addr uint32) (uint32, uint32, uint32) {
	// The offset is the lowest OffsetBits bits.
	// Example: 4 offset bits -> mask 0b1111.
	offsetMask := (uint32(1) << c.OffsetBits) - 1
	offset := addr & offsetMask

	// The index is the next IndexBits bits.
	// Shift the offset away, then keep the low bits (NumSets - 1 is the mask).
	indexMask := uint32(c.NumSets - 1)
	index := (addr >> c.OffsetBits) & indexMask

	// The tag is everything above the offset and index.
	tag := addr >> (c.OffsetBits + c.IndexBits)

	return tag, index, offset
}

// Access simulates the CPU reading one address.
// It updates the statistics and returns what happened (HIT or MISS).
func (c *Cache) Access(addr uint32) Result {
	c.clock++
	c.Stats.Accesses++

	tag, index, offset := c.Split(addr)
	result := Result{Address: addr, Tag: tag, Index: index, Offset: offset}

	// The index tells us which set the block must be in.
	// Note: set shares memory with c.Sets[index], so changing set[i]
	// changes the real cache.
	set := c.Sets[index]

	// 1. Look for the block: a valid line with the same tag is a HIT.
	for i := 0; i < len(set); i++ {
		if set[i].Valid && set[i].Tag == tag {
			set[i].LastUsed = c.clock // remember this use for LRU
			c.Stats.Hits++
			result.Hit = true
			return result
		}
	}

	// 2. Not found: it is a MISS. Pick a line and load the block into it.
	c.Stats.Misses++
	pos := c.chooseLine(set)

	if set[pos].Valid {
		// The line already holds another block, so that block is evicted.
		c.Stats.Evictions++
		result.Evicted = true
		result.EvictedTag = set[pos].Tag
	}

	set[pos] = Line{
		Valid:    true,
		Tag:      tag,
		LastUsed: c.clock,
		LoadedAt: c.clock,
	}
	return result
}

// chooseLine returns the position in the set where a new block should go:
// an empty line if there is one, otherwise the line picked by the
// replacement policy.
func (c *Cache) chooseLine(set []Line) int {
	// First choice: an empty line, so nothing has to be evicted.
	for i := 0; i < len(set); i++ {
		if !set[i].Valid {
			return i
		}
	}

	// The set is full. Evict the line with the oldest (smallest) timestamp.
	// LRU looks at LastUsed, FIFO looks at LoadedAt.
	victim := 0
	for i := 1; i < len(set); i++ {
		if c.timestamp(set[i]) < c.timestamp(set[victim]) {
			victim = i
		}
	}
	return victim
}

// timestamp returns the time value the replacement policy compares:
// the last use for LRU, or the load time for FIFO.
func (c *Cache) timestamp(line Line) uint64 {
	if c.Policy == PolicyFIFO {
		return line.LoadedAt
	}
	return line.LastUsed
}

// HitRate returns hits ÷ accesses as a percentage (0 to 100).
// It returns 0 when there were no accesses, so we never divide by zero.
func (s Stats) HitRate() float64 {
	if s.Accesses == 0 {
		return 0
	}
	return float64(s.Hits) / float64(s.Accesses) * 100
}

// MissRate returns misses ÷ accesses as a percentage (0 to 100).
// It returns 0 when there were no accesses, so we never divide by zero.
func (s Stats) MissRate() float64 {
	if s.Accesses == 0 {
		return 0
	}
	return float64(s.Misses) / float64(s.Accesses) * 100
}

// isPowerOfTwo reports whether n is 1, 2, 4, 8, ...
// A power of 2 has exactly one 1 bit, so n & (n-1) clears it and gives 0.
// Example: 8 = 0b1000, 7 = 0b0111, 8 & 7 = 0.
func isPowerOfTwo(n int) bool {
	return n > 0 && n&(n-1) == 0
}

// log2 returns how many times n can be divided by 2 before it reaches 1.
// For a power of 2 this is the number of bits needed: log2(16) = 4.
func log2(n int) uint {
	var count uint = 0
	for n > 1 {
		n = n / 2
		count++
	}
	return count
}
