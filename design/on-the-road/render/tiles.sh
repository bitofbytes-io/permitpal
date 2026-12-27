#!/bin/sh
cd "${1:?tiles directory required}" || exit 1
for x in $(seq 134 150); do
    for y in $(seq 198 208); do
        echo "$x $y"
    done
done | xargs -P 24 -n 2 sh -c '
    name="9_${1}_${2}.png"
    curl -fsS -m 30 -o "$name.part" "https://s3.amazonaws.com/elevation-tiles-prod/terrarium/9/$1/$2.png" &&
        mv "$name.part" "$name" || { echo "Failed tile $1 $2" >&2; exit 1; }
' tile
