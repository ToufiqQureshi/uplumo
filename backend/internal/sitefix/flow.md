# Flow

Every call goes to the customer's own platform account. **Paid calls per
click: 0. Credits: 0.** No call starts on page load except reading the
connection (`status`, database only) and the page list (`pages`, one
platform read of up to 5 requests of 100 pages each).

## Connect

screen -> `sites` (token checked, not stored) -> customer picks a site ->
`connect` (token checked again, site must be in the list, stored encrypted).

## Apply (one click)

screen -> `apply` -> `Service.Apply`

1. Validate: trimmed, not blank, title at most 200 and description at most 500 characters.
2. Plan check (`Publishing` feature), load connection, decrypt token.
3. In one transaction: advisory lock on (project, page), read the live page,
   skip fields that already hold the new value, write the rest (Webflow:
   both SEO fields are sent, the untouched one with its live value), record
   one `go_site_fixes` row per changed field.

Platform requests per click: 2 (read + write). A double click: the second
waits for the lock, reads the new value and writes nothing.

## Undo

`undo` -> lock the page, read it live; only if the field still holds what
Uplumo wrote, write the old value back and mark the fix `undone`.

## Publish (Webflow only)

`publish` -> read the site's custom domains, publish the whole site.
Webflow allows one publish a minute.
