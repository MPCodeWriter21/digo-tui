# Add Explorer search, filter, and path jump

- STATUS: CLOSED
- PRIORITY: 78
- TAGS: ui, explorer, search

The Explorer can only navigate one directory at a time and has no way to find entries or jump to a typed path.

Add internal/search with recursive name and name+content modes. Run both below the current directory, skipping hidden directories, node_modules, symlinked directories, binary files, and files above 2 MiB, with a result cap and cancellation.

Add four Explorer flows with distinct shortcuts: / filters the current listing live by name, f searches names recursively, c searches names and content, and J jumps to a typed or pasted full or relative path. Search results are navigable and open the matched entry. Filtering must not hide selected entries from copy or delete operations.
