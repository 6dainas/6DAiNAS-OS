import sys, os
from PIL import Image
out = sys.argv[1]
for n in sys.argv[2:]:
    b = Image.open(f"{out}/issue-{n}-before.png").convert("RGB")
    a = Image.open(f"{out}/issue-{n}-after.png").convert("RGB")
    w, h = max(b.width, a.width), max(b.height, a.height)
    frames = []
    for im in (b, a):
        canvas = Image.new("RGB", (w, h), (13, 17, 23))
        canvas.paste(im, (0, 0))
        frames.append(canvas.resize((w * 2 // 3, h * 2 // 3), Image.LANCZOS).quantize(colors=128, method=Image.Quantize.MEDIANCUT))
    frames[0].save(f"{out}/issue-{n}-before-after.gif", save_all=True, append_images=frames[1:], duration=[3500, 3500], loop=0, optimize=True)
    print(n, "gif", os.path.getsize(f"{out}/issue-{n}-before-after.gif") // 1024, "KB")
