# Sphinx configuration for the SHARD Network documentation (Phase 0).
#
# Reproducibility notes:
#   * Every Python dependency is pinned in ../requirements.txt.
#   * No build timestamps are written into pages (html_last_updated_fmt is None).
#   * build.ps1 / build.sh set SOURCE_DATE_EPOCH so any date Sphinx does use is fixed.

project = "SHARD Network"
author = "SHARD contributors"
copyright = "2026, SHARD contributors"
release = "0.1-draft"
version = "0.1"

extensions = [
    "myst_parser",
    "sphinx.ext.todo",
]

source_suffix = {".md": "markdown", ".rst": "restructuredtext"}
root_doc = "index"
exclude_patterns = ["_build", "Thumbs.db", ".DS_Store", "diagrams/README.md"]

myst_enable_extensions = [
    "colon_fence",
    "deflist",
    "attrs_inline",
    "attrs_block",
]
myst_heading_anchors = 3

# Fail loudly on broken cross-references (the build script also passes -W).
nitpicky = False
suppress_warnings = []

# -- HTML ---------------------------------------------------------------------
html_theme = "furo"
html_title = "SHARD Network docs"
html_static_path = ["_static"]
html_css_files = ["shard.css"]
html_logo = "_static/logo.svg"
html_favicon = "_static/favicon.svg"
html_last_updated_fmt = None
html_show_sourcelink = True
html_copy_source = True

html_theme_options = {
    "announcement": (
        "<strong>Design draft, not live.</strong> SHARD is a specification in progress. "
        "No network, token or software release exists yet."
    ),
    "sidebar_hide_name": False,
    "navigation_with_keys": True,
}

# -- Link check (`build.ps1 -LinkCheck`) -------------------------------------
linkcheck_timeout = 20
linkcheck_retries = 2
linkcheck_anchors = False

# These sites refuse automated requests (HTTP 403) or render client-side (404 to bots) but open
# normally in a browser. Their URLs were confirmed via web search on 2026-11-21, not by this tool; check them by hand.
linkcheck_ignore = [
    r"https://www\.theblock\.co/.*",
    r"https://cryptopotato\.com/.*",
    r"https://doi\.org/10\.1145/.*",
    r"https://scrt\.network/blog/.*",
    r"https://blockworks\.co/.*",  # added 2026-11-30
]
