## PROFILE-UNREAD-1: Account → Profile shows its form only once the saved preferences are read (1 January 2027)

Why. The form starts from defaults written in the page, and **Save profile** sends every field. When the read of
`GET /api/v2/profile` failed, or had not answered yet, the form was there all the same, so changing the theme and saving
also replaced the time zone, the skill name prefix, the terminal history choice and both Factory choices with defaults.

What changed. `web/src/lib/Account.svelte` keeps whether the profile is being read, was read or failed (`profileRead`).
Until it is read the **Your preferences** panel holds a skeleton, or "Your preferences could not be read." with **Try
again**, as Sign-ins and API tokens do. The form, the save and the API are as they were.

Checked. The `unread profile` case in `web/tests/account-profile.e2e.mjs` holds the read, fails it, tries again and saves:
without the fix it fails, as the form is there while nothing has been read.

Also. `web/tests/skill-open.e2e.mjs` failed for every change from 1 January 2027: its history was dated November 2026, and
the page adds the year to a date that is not this year's. Its dates now follow the current year.
