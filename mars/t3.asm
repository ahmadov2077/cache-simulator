# T3 check in MARS 4.5: read 256 words of an array in order.
#
# Steps:
#   1. Open this file in MARS and assemble it.
#   2. Tools -> Data Cache Simulator:
#        Placement policy: Direct Mapping
#        Number of blocks: 64
#        Cache block size (words): 4      (= 16 bytes, so a 1 KB cache)
#   3. Click "Connect to MIPS", then run the program.
#   Expected: 75% hit rate (64 misses, 192 hits), same as:
#        go run . -size 1024 -block 16 traces/t3.txt

        .data
array:  .space 1024             # 256 words = 1024 bytes

        .text
main:
        la   $t0, array         # $t0 = address of array[0]
        li   $t1, 0             # $t1 = i = 0
        li   $t2, 256           # $t2 = number of words
loop:
        beq  $t1, $t2, done     # stop when i == 256
        lw   $t3, 0($t0)        # read array[i]  (this is the cache access)
        addi $t0, $t0, 4        # move to the next word
        addi $t1, $t1, 1        # i = i + 1
        j    loop
done:
        li   $v0, 10            # exit
        syscall
