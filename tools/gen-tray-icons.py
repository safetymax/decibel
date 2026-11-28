"""Tray icons for the desktop app: the app icon plus a small status badge.
idle (no badge), voice (sky ring: in a voice channel), talking (mint dot: you're being heard),
muted (raspberry badge with a bar), deafened (raspberry badge, two bars). Steady states, no blinking.
Run: python3 tools/gen-tray-icons.py"""
from PIL import Image, ImageDraw
import os
base = os.path.join(os.path.dirname(__file__), '..', 'desktop', 'src-tauri', 'icons')
src = Image.open(os.path.join(base, 'icon.png')).convert('RGBA')
out = os.path.join(base, 'tray')
for size in (32, 64):
    s = size * 4  # draw large, scale down for smooth edges
    for name in ('idle', 'voice', 'talking', 'muted', 'deafened'):
        im = src.resize((s, s), Image.LANCZOS)
        d = ImageDraw.Draw(im)
        r = int(s * 0.25)
        cx, cy = s - r - 2, s - r - 2
        box = (cx - r, cy - r, cx + r, cy + r)
        if name == 'voice':
            d.ellipse(box, fill=(21, 19, 28, 255))
            d.ellipse(box, outline=(157, 183, 213, 255), width=max(4, s // 22))
        elif name == 'talking':
            d.ellipse(box, fill=(21, 19, 28, 255))
            d.ellipse((cx - r + s // 22, cy - r + s // 22, cx + r - s // 22, cy + r - s // 22), fill=(143, 209, 176, 255))
        elif name in ('muted', 'deafened'):
            d.ellipse(box, fill=(255, 122, 138, 255))
            w = max(4, s // 20)
            bars = [0] if name == 'muted' else [-r // 3, r // 3]
            for off in bars:
                d.line((cx - r // 2 + off, cy + r // 2, cx + r // 2 + off, cy - r // 2), fill=(21, 19, 28, 255), width=w)
        im.resize((size, size), Image.LANCZOS).save(os.path.join(out, f'{name}-{size}.png'))
print('ok')

# Unread counter badges (Dev News wish #2): coral circle top-right with the count, drawn on a transparent
# 64 px canvas; the app composites one over the state icon (tray) or uses it alone (Windows taskbar overlay).
# Digits in Atkinson Hyperlegible Next (the UI font): converted from the site's woff2 when available.
from PIL import ImageFont
font_src = os.path.join(os.path.dirname(__file__), '..', 'site', 'node_modules', '@fontsource-variable', 'atkinson-hyperlegible-next', 'files', 'atkinson-hyperlegible-next-latin-wght-normal.woff2')
def badge_font(px):
    try:
        from fontTools.ttLib import TTFont
        import io
        f = TTFont(font_src); f.flavor = None
        buf = io.BytesIO(); f.save(buf); buf.seek(0)
        ft = ImageFont.truetype(buf, px)
        try: ft.set_variation_by_axes([800])
        except Exception: pass
        return ft
    except Exception:
        return ImageFont.truetype('/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf', px)
for label in [str(n) for n in range(1, 10)] + ['9+']:
    s = 256
    im = Image.new('RGBA', (s, s), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    r = 64 if label != '9+' else 72
    cx, cy = s - r - 4, r + 4
    d.ellipse((cx - r - 10, cy - r - 10, cx + r + 10, cy + r + 10), fill=(21, 19, 28, 255))  # dark ring separates it from the icon
    d.ellipse((cx - r, cy - r, cx + r, cy + r), fill=(255, 143, 126, 255))
    ft = badge_font(108 if label != '9+' else 86)
    d.text((cx, cy + 4), label, font=ft, fill=(42, 15, 11, 255), anchor='mm')
    name = 'plus' if label == '9+' else label
    im.resize((64, 64), Image.LANCZOS).save(os.path.join(out, f'count-{name}-64.png'))
    # Windows taskbar overlay: the badge alone, full size.
    ov = im.crop((cx - r - 10, cy - r - 10, cx + r + 10, cy + r + 10)).resize((32, 32), Image.LANCZOS)
    ov.save(os.path.join(out, f'overlay-{name}-32.png'))
