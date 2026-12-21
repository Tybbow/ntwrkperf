#!/usr/bin/env python3
"""Allège les PNG d'un dossier (sans ses sous-dossiers d'archives avant/après) : 256 couleurs indexées, sans tramage.

Usage : optimise.py <dossier>   (docs/captures et docs/captures/en ; les dossiers revision-editoriale et cartographie, preuves
datées, ne sont pas touchés)
"""
import os
import sys

from PIL import Image

root = sys.argv[1]
for d in [root, os.path.join(root, 'en')]:
    if not os.path.isdir(d):
        continue
    for name in sorted(os.listdir(d)):
        if not name.endswith('.png'):
            continue
        path = os.path.join(d, name)
        before = os.path.getsize(path)
        im = Image.open(path)
        if im.mode == 'P':  # déjà indexée (passage précédent) : on ne la recompresse pas, elle perdrait des nuances
            continue
        im = im.convert('RGB')
        im.quantize(colors=256, method=Image.Quantize.MEDIANCUT, dither=Image.Dither.NONE).save(path, optimize=True)
        print(f'{path} : {before // 1024} → {os.path.getsize(path) // 1024} Kio')
