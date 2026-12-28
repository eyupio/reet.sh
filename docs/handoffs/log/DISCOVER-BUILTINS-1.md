## DISCOVER-BUILTINS-1: Find built-in skills on Skills and Community (27 December 2026)

The controller already served a built-in by its public address. Community only read public lists, and Skills
only searched the current library tab, so searching for a new built-in could return nothing on both pages.

Community now merges the embedded catalogue by hosted ID and preserves public list counts. Browse all opens
the searchable Skills tab when the rack cannot show everything. Community Save uses the local hosted URL
so the server recognises the skill and copies its files. It still offers Active or Archived.

The Active tab requests built-in summaries once with its first read. Unowned matches stay outside library
counts, selection, sync and export. Add to library uses the existing write path. A matching archived skill
can be found without reactivating it. Discovery does not add a skill to any account.

Checked the API from an empty library through a saved copy, merging existing list entries and the public
audience boundary. Browser fixtures exercise both pages, including desktop, tablet, phone and both themes.

The empty library fixture with a matching skill from the embedded catalogue is shown on
[desktop](../../images/ui/discover-builtins-desktop.png) and [phone](../../images/ui/discover-builtins-phone.png).
