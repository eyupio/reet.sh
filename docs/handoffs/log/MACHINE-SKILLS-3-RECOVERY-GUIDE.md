# Find the previous Core skill version

Machines → Review skills on this machine → Core preview → Latest update now
puts the machine, previous revision and copyable backup path in the receipt.
Recovery details open by default if the result is uncertain. An uncertain
receipt gives a place to look, not a promise that a backup exists.

The guidance starts with copying the backup to a separate folder outside shared
skills, then comparing it with the live copy. The UI does not restore, modify,
download or run anything. It does not repin Core. No new controller or connector
contract. The action uses the existing clipboard helper with selectable text
when clipboard access is denied.

Verified the production build with the Core Skills Playwright fixture at
320/390/1440 px, dark and light, touch and keyboard. It checks the actual
clipboard value, denied clipboard access, no write request, and the uncertain
receipt. Inspected the rendered recovery section at all three widths. All 153
web test files passed; Svelte reported zero warnings or errors. No live machines
or physical handset were used.
