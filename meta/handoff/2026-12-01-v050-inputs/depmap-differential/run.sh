#!/bin/bash
# usage: run.sh <binary> <depth> [budget]
set -u
BIN=$1; D=$2; B=${3:-}
P=${P:?set P to a scratch directory holding bin/canon-base and bin/canon-new}
W=$P/probe/w-$(basename $BIN)-$D-${B:-def}
rm -rf $W; mkdir -p $W/p
cd $W
python3 -I $P/probe/gen.py $D >/dev/null
if [ -n "$B" ]; then
  printf 'project probe {\n  canon: "0.2"\n  budget: %s\n}\n' "$B" > project.canon
else
  printf 'project probe {\n  canon: "0.2"\n}\n' > project.canon
fi
CANON_P12_STEPS=$W/steps.txt /usr/bin/time -f "%e %U %M" -o $W/time.txt timeout 300 systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local TMPDIR=$P/tmp $BIN check > $W/out.txt 2>&1
ec=$?
echo "d=$D budget=${B:-def} exit=$ec time(wall user rssKB)=$(tail -1 $W/time.txt) out=$(md5sum < $W/out.txt | cut -c1-8) lines=$(wc -l < $W/out.txt) $(cat $W/steps.txt 2>/dev/null)"
