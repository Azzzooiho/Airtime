#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
# Makes a generated test clip: a block jumps 44.1 cm (0.6 s in the air) beside a
# running stopwatch. Filmed at 240 fps, saved eight times slower, like a phone.
# Usage: clip.sh OUTPUT.mp4 [CODEC]
set -euo pipefail
codec=(-c:v libx264 -preset ultrafast)
[ "${2:-}" != vp9 ] || codec=(-c:v libvpx-vp9 -deadline realtime -cpu-used 8 -b:v 2M)
font="$(fc-match -f '%{file}' monospace 2>/dev/null || true)"
y='1000-max(0,if(between(t,1.99999,2.59999),(4.905*0.3*0.3-4.905*pow(t-2.3,2))*600,0))'
ffmpeg -v error -nostdin -y \
  -f lavfi -i "color=0xd8c7b0:s=720x1280:r=240:d=5.5" \
  -f lavfi -i "color=0x7a5a48:s=720x180:r=240:d=5.5" \
  -f lavfi -i "color=0x30304a:s=120x100:r=240:d=5.5" \
  -filter_complex "[0][1]overlay=0:1100[a];[a][2]overlay=x=300:y='$y':eval=frame[b];[b]drawtext=${font:+fontfile=$font:}text='%{eif\:floor(t)\:d}.%{eif\:mod(floor(t*100+0.001)\,100)\:d\:2}':fontsize=120:x=60:y=120:fontcolor=black:box=1:boxcolor=white:boxborderw=20,setpts=8*PTS" \
  "${codec[@]}" -pix_fmt yuv420p -fps_mode passthrough -video_track_timescale 90000 -metadata location=+48.8584+002.2945/ "$1"
