"""Generate the stax-xml runtime comparison input and verify all six files."""

import hashlib
import sys
from pathlib import Path

out = Path(sys.argv[1])
with out.open("xb") as f:
    f.write(b'<?xml version="1.0" encoding="UTF-8"?>\n<root>\n')
    for i in range(56939):
        f.write((
            f'  <book id="book-{i}" lang="en" code="{i % 97}">'
            f'<title>Runtime Benchmark {i}</title><author>Author {i % 4096}</author>'
            f'<description>Full string checksum text payload {i} with stable words and numbers.</description>'
            f'<chapter number="1">Intro {i}</chapter><chapter number="2">Body {i}</chapter></book>\n'
        ).encode("ascii"))
    f.write(b"</root>\n")

for line in Path(__file__).with_name("expected.tsv").read_text().splitlines():
    name, events, checksum, digest = line.split()
    path = out if out.stem == name else Path("bench/corpus") / (name + ".xml")
    if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
        sys.exit(f"Unexpected corpus content in {path}")
    print(f"{name}  {digest}")
