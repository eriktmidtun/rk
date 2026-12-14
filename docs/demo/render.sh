#!/bin/sh
# Runs inside the rk-demo image (see record.sh): records demo.tape, then burns in its captions.
# The intermediate video stays in /tmp; only demo.gif is written to /vhs.
set -eu
cd /tmp
cp /vhs/demo.tape .
vhs -q demo.tape
length=$(ffprobe -v error -show_entries format=duration -of csv=p=0 demo.mp4)
captions demo.tape /usr/share/fonts/truetype/dejavu/DejaVuSans.ttf /tmp "$length" > filter.txt
ffmpeg -y -loglevel error -i demo.mp4 -/filter_complex filter.txt /vhs/demo.gif
