## MANAGE-PROJECT-MENUS-1: Keep project and group menus inside Manage projects (2027-01-01)

The scrolling list clipped actions below the footer. Both menus now measure the space above and below the trigger,
open upwards when needed and scroll within the available height. The panel updates placement on scroll and resize
and closes the menu when its trigger leaves view. A shared details name keeps only one menu open, including when
the keyboard opens a second menu without a pointer press.

Checked the production build and the Home browser section `manage project menus` in Chromium with synthetic projects.
It covers the first, middle and last project menus and a group menu at 1073 and 390 px, light and dark, including
access to the final action and Escape. Other browsers were not exercised.

The web checks passed across 179 test files. Svelte reported no errors and one unrelated warning.
