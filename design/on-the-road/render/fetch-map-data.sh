#!/bin/sh
# Only needed to redraw relief.webp or route64.json. Fetches US 64 from
# OpenStreetMap and elevation tiles, then rebuilds both files.
set -e
cd "$(dirname "$0")" && mkdir -p work/tiles work/img
curl -sf -m 170 -A "map-build/1.0" --data-urlencode 'data=[out:json][timeout:150];area["ISO3166-2"="US-NC"]->.nc;way(area.nc)["highway"]["ref"~"(^|;) ?US 64( |;|$)"];out geom;' https://overpass-api.de/api/interpreter -o work/us64.json
sh tiles.sh work/tiles
.venv/bin/python geo.py
.venv/bin/python relief.py
