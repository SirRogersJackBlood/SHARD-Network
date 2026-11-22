# Diagram sources

Every diagram on the site is hand-written SVG in this folder. The SVG file *is* the source:
edit it in a text editor, keep colours inside the file, and keep a `<title>` and `<desc>` for
screen readers. Do not add PNG or JPG exports; the acceptance check rejects raster images under
`docs/`.

| File | Used on |
|---|---|
| `layers.svg` | Architecture overview |
| `enrollment.svg` | Node spec: hardware and TPM |
| `roadmap.svg` | Roadmap |
