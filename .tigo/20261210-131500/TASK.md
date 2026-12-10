# Separate Explorer kind tag from the size column

- STATUS: CLOSED
- PRIORITY: 60
- TAGS: ui, explorer, fix

Rows for special directories render the kind tag right after the name and the size column without a separator, producing text like node526.7 MiB. Add a separator cell before the size column and account for it in the name width. Cover it with a regression test.
