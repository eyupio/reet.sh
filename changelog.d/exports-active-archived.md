- **Exports and the admin overview say Active and Archived**: the Markdown export groups skills as Active and Archived,
  the CSV export loses its `bookmarked` and `used` columns, and the admin overview counts active and archived skills.
  `PATCH /api/skill` and `POST /api/skills` now refuse `bookmarked` and `used` with a 400 that says to send status
  active or archived.
