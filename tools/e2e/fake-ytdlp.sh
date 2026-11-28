#!/bin/sh
# A stand-in for yt-dlp in e2e tests (DECIBEL_YTDLP, --dev only): one known song, a 60 s tone as Opus/WebM.
case "$*" in
  *--version*) echo 2026.11.01 ;;
  *--print*) printf 'jNQXAC9IVRw\t60\tjawed\tMe at the zoo\n' ;;
  *"-o -"*) exec ffmpeg -loglevel error -f lavfi -i "sine=f=330:d=60" -c:a libopus -b:a 32k -f webm pipe:1 ;;
esac
