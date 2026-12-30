# Copyright (c) 2026 Aristarh Ucolov.
"""Writes internal/vanilla/since.txt: which DayZ version brought a class or an
event to Bohemia's mission files, and on which maps it appears by itself.

The panel uses it to see how old a server's types.xml and events.xml are and
what the game has gained since ("New in DayZ", internal/vanilla). The names
come from the public history of Bohemia's own repository
(github.com/BohemiaInteractive/DayZ-Central-Economy); the only other thing
kept is whether an entry's amount is above zero. Run it after a DayZ update that brings new things:

    python tools/vanilla_since.py [folder for the downloads]

It needs the GitHub CLI (gh) for the list of versions. Add the new DayZ
version to VERSIONS first."""
import concurrent.futures
import os
import re
import subprocess
import sys
import tempfile

REPO = "BohemiaInteractive/DayZ-Central-Economy"
MAPS = ["chernarusplus", "enoch", "sakhal", "nasdara"]
KINDS = ["types", "events"]
# The day from which the repository holds a version's files. Older ones count
# as the first.
VERSIONS = [
    ("2019-01-01", "1.20"), ("2023-05-01", "1.21"), ("2023-08-01", "1.22"), ("2023-11-01", "1.23"),
    ("2024-02-01", "1.24"), ("2024-04-20", "1.25"), ("2024-10-01", "1.26"), ("2025-02-01", "1.27"),
    ("2025-06-01", "1.28"), ("2026-04-01", "1.29"), ("2026-10-01", "1.30"),
]
OUT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "internal", "vanilla", "since.txt")


def letter(date):
    return chr(ord("a") + max(i for i, (day, _) in enumerate(VERSIONS) if day <= date))


def revisions():
    for m in MAPS:
        for kind in KINDS:
            path = "dayzOffline.%s/db/%s.xml" % (m, kind)
            out = subprocess.run(["gh", "api", "repos/%s/commits?path=%s&per_page=100" % (REPO, path), "--jq",
                                  ".[]|[.sha,.commit.committer.date[0:10]]|@tsv"], capture_output=True, check=True)
            for line in out.stdout.decode().splitlines():
                sha, date = line.split("\t")
                yield m, kind, date, sha, path


def fetch(folder, rev):
    m, kind, date, sha, path = rev
    to = os.path.join(folder, "%s.%s.%s.%s.xml" % (m, kind, date, sha[:10]))
    if not os.path.exists(to):
        got = subprocess.run(["curl", "-s", "-f", "-m", "60", "https://raw.githubusercontent.com/%s/%s/%s" % (REPO, sha, path)],
                             capture_output=True, check=True)
        with open(to, "wb") as f:
            f.write(got.stdout)
    with open(to, encoding="utf-8", errors="replace") as f:
        text = re.sub(r"<!--.*?-->", "", f.read(), flags=re.S)
    names = {}
    for name, body in re.findall(r'<(?:type|event)\s+name="([^"]+)"\s*(?:/>|>(.*?)</(?:type|event)>)', text, flags=re.S):
        amount = re.search(r"<nominal>\s*(\d+)", body)
        off = re.search(r"<active>\s*0", body)
        names[name] = names.get(name, False) or bool(amount and int(amount.group(1)) and not off)
    return m, kind, date, names


def main():
    folder = sys.argv[1] if len(sys.argv) > 1 else tempfile.mkdtemp(prefix="vanilla-")
    os.makedirs(folder, exist_ok=True)
    with concurrent.futures.ThreadPoolExecutor(6) as pool:
        files = list(pool.map(lambda r: fetch(folder, r), list(revisions())))
    # The game does not mind capitals, and its files write some names two ways.
    since = {kind: {} for kind in KINDS}
    now = {kind: {m: {} for m in MAPS} for kind in KINDS}
    spelt = {}
    for m, kind, date, names in sorted(files, key=lambda f: f[2]):
        for name in names:
            since[kind].setdefault(name.lower(), {}).setdefault(m, letter(date))
            spelt[name.lower()] = name
        now[kind][m] = {name.lower(): spawns for name, spawns in names.items()}
    out = [
        "# Which DayZ version brought a class (types.xml) or an event (events.xml) to",
        "# Bohemia's mission files, written by tools/vanilla_since.py from the public",
        "# history of github.com/" + REPO + ".",
        "# A letter per map (" + ", ".join(MAPS) + "): a capital when it",
        "# appears there by itself (an amount above zero), \"-\" when it is not there.",
    ]
    out += ["%s %s" % (chr(ord("a") + i), v) for i, (_, v) in enumerate(VERSIONS)]
    for kind in KINDS:
        out.append("[%s]" % kind)
        for name in sorted(since[kind]):
            row = "".join("-" if name not in now[kind][m] else since[kind][name][m].upper() if now[kind][m][name] else since[kind][name][m]
                          for m in MAPS)
            if row.strip("-"):
                out.append("%s %s" % (spelt[name], row))
    with open(OUT, "w", encoding="utf-8", newline="\n") as f:
        f.write("\n".join(out) + "\n")
    print(OUT, len(out), "lines")


if __name__ == "__main__":
    main()
