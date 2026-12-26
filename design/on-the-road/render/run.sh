#!/bin/sh
# Render one view. Example: sh run.sh region=coast view=desk scale=.5 spp=48 lit=10 out=test
cd "$(dirname "$0")" && .venv/bin/python scene.py "$@" 2>&1 | grep -E "DONE|line [0-9]|rror:"
