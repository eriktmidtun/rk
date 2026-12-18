#!/bin/sh
# Runs inside the rk-demo image (see record.sh): records <name>.tape, then burns in its captions.
# The intermediate video stays in /tmp; only <name>.gif is written to /vhs.
set -eu
name=${1:-demo}
cd /tmp
cp "/vhs/$name.tape" .
vhs -q "$name.tape"
length=$(ffprobe -v error -show_entries format=duration -of csv=p=0 "$name.mp4")
captions "$name.tape" /usr/share/fonts/truetype/dejavu/DejaVuSans.ttf /tmp "$length" > filter.txt
ffmpeg -y -loglevel error -i "$name.mp4" -/filter_complex filter.txt "/vhs/$name.gif"
