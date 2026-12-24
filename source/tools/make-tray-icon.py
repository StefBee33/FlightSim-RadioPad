# SPDX-FileCopyrightText: 2026/2027 StefBee33
# SPDX-License-Identifier: GPL-3.0-or-later
# See LICENSE and LICENSE-NOTICE.md.
"""Generate the pixel-art tray icon used by FlightSim RadioPad.

Requires Python 3 and Pillow. Example:
    python tools/make-tray-icon.py tray.ico
"""
import argparse
from pathlib import Path
from PIL import Image, ImageDraw
from io import BytesIO
from struct import pack

SIZES = (16,20,24,32,48,64)
BG, GREEN, AMBER, WHITE = ("#111821", "#b9f4b4", "#ffd080", "#f0f3f5")
def edge(n):
    im=Image.new("RGBA",(n,n))
    ImageDraw.Draw(im).rounded_rectangle((0,0,n-1,n-1),radius=max(1,round(n/10)),fill=BG)
    return im

FONT5={
 "C":["011","100","100","100","011"],
 "O":["010","101","101","101","010"],
 "M":["101","111","101","101","101"],
 "1":["01","11","01","01","01"],
 "R":["11","11","10","11","11"],
 "X":["101","101","010","101","101"],
 "I":["1","1","1","1","1"],
 "c":["01","10","10","10","01"],
}
def pixel(n):
    im=Image.new("RGBA",(16,16))
    def word(s,x,y,tone):
        d=ImageDraw.Draw(im)
        for ch in s:
            for j,row in enumerate(FONT5[ch]):
                for i,bit in enumerate(row):
                    if bit=="1": d.point((x+i,y+j),fill=tone)
            x+=len(FONT5[ch][0])+1
    word("COM1",1,2,WHITE)
    word("RX",0,10,GREEN)
    word("MIc",7,10,AMBER)
    return Image.alpha_composite(edge(n),im.resize((n,n),Image.Resampling.NEAREST))

def write_ico(path, fn):
    blobs=[]
    for n in SIZES:
        b=BytesIO(); fn(n).save(b,format="PNG"); blobs.append(b.getvalue())
    at=6+16*len(blobs)
    data=bytearray(pack("<HHH",0,1,len(blobs)))
    for n,b in zip(SIZES,blobs):
        data+=pack("<BBBBHHII",n,n,0,0,1,32,len(b),at);at+=len(b)
    Path(path).write_bytes(data+b"".join(blobs))
    read=Image.open(path).ico
    assert read.sizes()=={(n,n) for n in SIZES}
    for n in SIZES: assert read.getimage((n,n)).tobytes()==fn(n).tobytes()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path, help="destination .ico file")
    args = parser.parse_args()
    if args.output.exists():
        parser.error("destination already exists; choose a fresh path")
    assert all(a in (0, 255) for *_, a in pixel(16).getdata())
    assert pixel(16).getpixel((0, 7))[3] == 255
    write_ico(args.output, pixel)
