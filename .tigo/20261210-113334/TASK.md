# Add nerd font icons with a config toggle

- STATUS: CLOSED
- PRIORITY: 60
- TAGS: ui, config

Show nerd font icons for files, folders, and recognized special directories in the Explorer, Temp files, and Duplicates listings.

Icons come from one shared helper so every screen stays consistent: folders, special kinds, and common file extensions and names. Special directories keep a text label when icons are off.

Add ui.nerd_fonts to the TOML config, default true. Set it to false on terminals without a nerd font; listings then render text only. Wire the flag through every screen option. Document the setting and the icon list.
