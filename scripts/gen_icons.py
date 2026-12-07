#!/usr/bin/env python3
"""生成 assets/app.ico 与四个托盘状态图标（tray_*.ico）。

仓库里只保存这个脚本，图标由构建流程即时生成，
这样源码可以完全文本化、也不需要在仓库里存放二进制资源。

用法：python scripts/gen_icons.py
依赖：Pillow（pip install pillow）
"""
import os

from PIL import Image, ImageDraw

SS = 8  # 超采样倍数，先画大图再缩小，边缘更干净
SIZE = 256
OUT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "assets")
ICO_SIZES = [256, 128, 64, 48, 32, 24, 16]

BLUE = (37, 99, 235)      # #2563eb
CYAN = (34, 211, 238)     # #22d3ee
WHITE = (255, 255, 255)
STATUS = {
    "online": (34, 197, 94),       # #22c55e
    "offline": (148, 163, 184),    # #94a3b8
    "connecting": (245, 158, 11),  # #f59e0b
    "error": (239, 68, 68),        # #ef4444
}


def gradient(size):
    """左上深蓝到右下青色的对角渐变。"""
    img = Image.new("RGB", (size, size))
    px = img.load()
    for y in range(size):
        for x in range(size):
            t = (x + y) / (2.0 * (size - 1))
            px[x, y] = tuple(int(BLUE[i] + (CYAN[i] - BLUE[i]) * t) for i in range(3))
    return img


def rounded_mask(size, radius):
    mask = Image.new("L", (size, size), 0)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, size - 1, size - 1], radius=radius, fill=255)
    return mask


def draw_wifi(draw, size, cy, color, width):
    """三条同心弧线，模拟 WiFi 信号。"""
    cx = size / 2
    for r in (size * 0.17, size * 0.27, size * 0.37):
        box = [cx - r, cy - r, cx + r, cy + r]
        draw.arc(box, start=215, end=325, fill=color, width=width)
    dot = size * 0.045
    draw.ellipse([cx - dot, cy - dot, cx + dot, cy + dot], fill=color)


def app_icon():
    size = SIZE * SS
    base = gradient(size).convert("RGBA")
    base.putalpha(rounded_mask(size, int(size * 0.22)))

    draw = ImageDraw.Draw(base)
    draw_wifi(draw, size, size * 0.60, WHITE, int(size * 0.045))

    # 右下的盾牌 + 对勾
    s = size * 0.34
    x0, y0 = size * 0.58, size * 0.54
    shield = [
        (x0 + s / 2, y0),
        (x0 + s, y0 + s * 0.22),
        (x0 + s, y0 + s * 0.62),
        (x0 + s / 2, y0 + s),
        (x0, y0 + s * 0.62),
        (x0, y0 + s * 0.22),
    ]
    draw.polygon(shield, fill=WHITE)
    draw.line(
        [
            (x0 + s * 0.28, y0 + s * 0.52),
            (x0 + s * 0.45, y0 + s * 0.70),
            (x0 + s * 0.74, y0 + s * 0.32),
        ],
        fill=BLUE,
        width=int(size * 0.032),
        joint="curve",
    )
    return base.resize((SIZE, SIZE), Image.LANCZOS)


def tray_icon(color):
    """托盘图标：透明底 + 同款图标 + 右下角状态色点。"""
    size = SIZE * SS
    img = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    base = app_icon().resize((size, size), Image.LANCZOS)
    inner = int(size * 0.86)
    base = base.resize((inner, inner), Image.LANCZOS)
    img.alpha_composite(base, (0, 0))

    draw = ImageDraw.Draw(img)
    r = size * 0.20
    cx, cy = size - r * 1.02, size - r * 1.02
    draw.ellipse([cx - r, cy - r, cx + r, cy + r], fill=color, outline=WHITE, width=int(size * 0.018))
    return img.resize((SIZE, SIZE), Image.LANCZOS)


def save_ico(img, path):
    img.save(path, format="ICO", sizes=[(s, s) for s in ICO_SIZES])


def main():
    os.makedirs(OUT, exist_ok=True)
    save_ico(app_icon(), os.path.join(OUT, "app.ico"))
    print("wrote assets/app.ico")
    for name, color in STATUS.items():
        save_ico(tray_icon(color), os.path.join(OUT, "tray_%s.ico" % name))
        print("wrote assets/tray_%s.ico" % name)


if __name__ == "__main__":
    main()
