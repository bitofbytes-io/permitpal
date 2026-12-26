#!/bin/sh
# Blender as a Python package, plus what grading needs. About 1.7 GB in .venv.
cd "$(dirname "$0")" && uv venv --python 3.13 .venv && VIRTUAL_ENV="$PWD/.venv" uv pip install bpy==5.3.1 numpy pillow OpenEXR
