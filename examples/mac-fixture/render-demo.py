"""Build README media from the three PNGs captured by TestNativeMacFixture."""

import argparse
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont


def font(name, size):
    return ImageFont.truetype(f"/System/Library/Fonts/{name}", size)


def render(window, stage):
    canvas = Image.new("RGB", (900, 380), "#131b23")
    draw = ImageDraw.Draw(canvas)
    heading = font("Helvetica.ttc", 34)
    sans = font("Helvetica.ttc", 20)
    mono = font("Menlo.ttc", 17)
    ink, muted, accent = "#f3f6f7", "#b2c0cc", "#7ee2bb"

    draw.text((36, 26), "Device UI MCP", fill=ink, font=heading)
    draw.text((38, 74), "MACOS  /  NATIVE FIXTURE", fill=muted, font=mono)
    draw.line((38, 107, 862, 107), fill="#40515e")
    draw.line((512, 128, 512, 342), fill="#40515e")

    # Ignore the window shadow when measuring the crop, then keep a small margin.
    alpha = window.getchannel("A")
    bounds = alpha.point(lambda value: 255 if value > 224 else 0).getbbox()
    if not bounds:
        raise ValueError("Captured window is blank")
    left, top, right, bottom = bounds
    window = window.crop((left - 6, top - 6, right + 6, bottom + 6))
    window.thumbnail((458, 215), Image.Resampling.LANCZOS)
    canvas.paste(window, (38 + (458 - window.width) // 2, 123 + (215 - window.height) // 2), window)

    labels = [
        ("find_element", "Find the Save button"),
        ("set_element_text", "Fill in the Record field"),
        ("click_element + wait_for", "Save and confirm the new label"),
    ]
    for index, (operation, detail) in enumerate(labels):
        y = 134 + 72 * index
        color = accent if index <= stage else muted
        draw.text((542, y), f"0{index + 1}  {operation}", fill=color, font=mono)
        draw.text((542, y + 24), detail, fill=ink if index == stage else muted, font=sans)
    return canvas


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("frames", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    names = ("01-find-element", "02-set-text", "03-saved")
    frames = []
    for stage, name in enumerate(names):
        with Image.open(args.frames / f"{name}.png") as frame:
            frames.append(render(frame.convert("RGBA"), stage))
    args.output.mkdir(parents=True, exist_ok=True)
    frames[-1].save(args.output / "device-ui-result.png", optimize=True)
    frames[0].save(
        args.output / "device-ui-demo.gif", save_all=True, append_images=frames[1:],
        duration=(2400, 2200, 4000), loop=0, disposal=1, optimize=True,
    )


if __name__ == "__main__":
    main()
