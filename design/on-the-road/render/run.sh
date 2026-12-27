#!/bin/sh
# Render one view. Example: sh run.sh region=coast view=desk scale=.5 spp=48 lit=10 out=test
cd "$(dirname "$0")" || exit 1
exec .venv/bin/python scene.py "$@"
