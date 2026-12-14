# Sphinx configuration for the hxe docs.
import os
import re
import subprocess

project = "hxe"
author = "Rangertaha"
copyright = "2025, Rangertaha"


def _version():
    # A release build passes the tag; otherwise use the last tag or dev.
    v = os.environ.get("HXE_VERSION", "")
    if not v:
        try:
            v = subprocess.run(
                ["git", "describe", "--tags", "--match", "v[0-9]*", "--abbrev=0"],
                capture_output=True, text=True, check=True,
            ).stdout.strip()
        except (OSError, subprocess.CalledProcessError):
            v = ""
    v = re.sub(r"^v", "", v)
    return v or "dev"


release = version = _version()

extensions = [
    "myst_parser",
    "sphinxcontrib.mermaid",
    "sphinx_copybutton",
]
source_suffix = {".md": "markdown"}
exclude_patterns = ["_build", "requirements.txt", "media"]
# Pygments' HCL lexer stops at labeled blocks, then highlights them in relaxed mode.
suppress_warnings = ["misc.highlighting_failure"]

myst_enable_extensions = ["colon_fence", "deflist"]
myst_heading_anchors = 3
myst_fence_as_directive = ["mermaid"]

html_theme = "furo"
html_title = f"hxe {release}"
html_static_path = ["_static"]
html_css_files = ["hxe.css"]
html_theme_options = {
    "source_repository": "https://github.com/rangertaha/hxe/",
    "source_branch": "main",
    "source_directory": "docs/",
}
mermaid_d3_zoom = False
copybutton_prompt_text = "$ "
