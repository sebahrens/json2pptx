#!/usr/bin/env python3
"""Regenerates fixtures/assets/*.png: small flat placeholder images (standard library only, deterministic).

paired.py copies them to <run dir>/assets/ so briefs that name $J/assets/<file> never hit a missing image."""
import os, struct, zlib

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "assets")


def png(path, w, h, pixel):
    raw = b"".join(b"\x00" + b"".join(bytes(pixel(x, y)) for x in range(w)) for y in range(h))

    def chunk(tag, data):
        c = struct.pack(">I", len(data)) + tag + data
        return c + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)

    with open(path, "wb") as f:
        f.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) +
                chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b""))


def console(x, y):
    """Dark console, red banner top-left, job queue block in the centre."""
    if y < 24 and x < 150:
        return (190, 50, 50)
    if 80 < x < 200 and 70 < y < 130:
        return (60, 120, 190)
    return (28, 32, 40)


def main():
    os.makedirs(OUT, exist_ok=True)
    # site photo: sky over a ground band with a dark building block
    png(os.path.join(OUT, "site-photo.png"), 240, 160,
        lambda x, y: (70, 110, 70) if y > 110 else ((60, 60, 70) if 70 < x < 170 and y > 50 else (170, 200, 225)))
    # headshot: head and shoulders silhouette on a neutral background
    png(os.path.join(OUT, "headshot.png"), 160, 160,
        lambda x, y: (90, 90, 100) if ((x - 80) ** 2 + (y - 62) ** 2 < 34 ** 2 or (y > 108 and abs(x - 80) < 62 - (y - 108))) else (215, 218, 222))
    png(os.path.join(OUT, "screenshot-ops-console.png"), 320, 200, console)


if __name__ == "__main__":
    main()
