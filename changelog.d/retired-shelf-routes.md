- **Six old skill routes are retired**: `DELETE /api/skill`, `POST /api/skills/remove`, `PATCH /api/skills`,
  `POST /api/skill/refresh`, `POST /api/skill/resolve` and `POST /api/skill/install-copy` now answer 410 and change
  nothing. Delete skills with `POST /api/v2/skills/delete`, change a status with `POST /api/v2/skills/status` and change
  one skill with `PATCH /api/skill`. `POST /api/v2/sync/jobs` also answers 410, and `GET /api/v2/sync` no longer lists
  `runs`, `targets` or `keepSynced`.
