# Cache Simulator (COA Fall 2026, project B1)

A cache simulator written in Go, using only the standard library. It reads a trace of
memory addresses and reports hits, misses and the hit rate. It supports direct-mapped,
set-associative and fully associative caches, with LRU or FIFO replacement.

## Run

```
go run . [flags] tracefile        # flags must come before the file
```

| Flag | Meaning | Default |
| --- | --- | --- |
| `-size` | cache size in bytes (power of 2) | 1024 |
| `-block` | block size in bytes (power of 2) | 16 |
| `-assoc` | lines per set: `1` (direct-mapped), `2`, `4`, ... or `full` | 1 |
| `-policy` | `lru` or `fifo` | lru |
| `-v` | verbose: print tag, index, offset and HIT/MISS for every access | off |
| `-sweep` | run many settings, changing one: `size`, `block` or `assoc` | off |
| `-csv` | with `-sweep`: also save the results to this CSV file | none |

Examples:

```
go run . -size 32 -block 4 -v traces/t1.txt                              # T1, textbook example
go run . -size 64 -block 16 -assoc 2 -v traces/t2.txt                    # T2 with 2-way
go run . -size 32 -block 16 -assoc full -policy fifo -v traces/lru_fifo.txt
```

## Sweeps and graphs

A sweep runs the same trace with many settings and changes only one of them. The other
settings come from the normal flags.

| Sweep | Values tried |
| --- | --- |
| `-sweep size` | cache size 64 B, 128 B, ... 64 KB |
| `-sweep block` | block size 4 B, 8 B, ... 256 B (sizes bigger than the cache are skipped) |
| `-sweep assoc` | 1, 2, 4, ... ways, up to fully associative |

```
go run . -sweep size  -csv results/size.csv  traces/loop.txt        # jumps from 75% to 93.75% at 4 KB
go run . -sweep block -csv results/block.csv traces/loop.txt        # bigger blocks, more spatial locality
go run . -sweep assoc -csv results/assoc.csv traces/two_arrays.txt  # 0% direct-mapped, 75% with 2 ways
```

To draw a graph, open the CSV in Excel or Google Sheets and make a line chart, with the
changed setting (for example `cache_size`) on the x-axis and `hit_rate` on the y-axis.

## Test

```
go test ./...
```

## Trace file format

One hex address per line (`0x58`, `58` and `0X58` all work). Blank lines are skipped
and everything after `#` is a comment.

## Files

| Path | What it does |
| --- | --- |
| `main.go` | reads the flags, runs the trace through the cache, prints the results |
| `sweep.go` | sweep mode: many settings, results table, CSV output |
| `cache/cache.go` | the cache: address split, hit/miss check, LRU/FIFO replacement |
| `trace/trace.go` | reads and checks trace files |
| `traces/` | trace files for the test cases (T1, T2, T3, LRU vs FIFO, empty file) and the sweeps (`loop.txt`, `two_arrays.txt`) |
| `mars/t3.asm` | MIPS program to check T3 in the MARS Data Cache Simulator |
| `results/` | CSV output of the sweeps, for graphs |
