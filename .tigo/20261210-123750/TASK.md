# Recognize Chrome user-data directories

- STATUS: CLOSED
- PRIORITY: 70
- TAGS: ui, special, icons

Chrome user-data roots such as a directory containing Local State plus Default/Preferences are not recognized. Only individual Chrome profiles that hold Preferences and History/Bookmarks/Cookies/Login Data at the top level are detected. This makes chrome-profile, chrome-data, and similar user-data directories show a plain folder icon and no chrome label.

Detect Chrome user-data roots by requiring Local State and a Default directory whose Preferences file exists. Reuse the ChromeProfile kind and chrome glyph. Add positive and negative tests, and document the marker rule in docs/SPECIAL_DIRS.md.
