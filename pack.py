"""Packs the finished ZIP: python3 pack.py "Second Brain installer.exe" WHERE"""
import os
import sys
import zipfile

NAME = "Second Brain installer 1.0.0"
HERE = os.path.dirname(os.path.abspath(__file__))


def pack(program, to):
    path = os.path.join(to, NAME + ".zip")
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        for source, name in ((program, "Second Brain installer.exe"), (os.path.join(HERE, "docs", "Guide.html"), "Guide.html"),
                             (os.path.join(HERE, "upgrade-rules.json"), "For Claude/upgrade-rules.json"), (os.path.join(HERE, "README.md"), "For Claude/README.md"),
                             (os.path.join(HERE, "LICENSE"), "For Claude/LICENSE")):
            z.write(source, f"{NAME}/{name}")
    return path


if __name__ == "__main__":
    print(pack(*sys.argv[1:3]))
