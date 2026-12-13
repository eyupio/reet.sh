# Review Core additions together

Machines → Review skills on this machine → Core preview lets a writer select
up to eight missing, pinned skills. Checkboxes sit beside the paths and exact
revisions. Already matching skills, local edits and items outside Core
cannot be selected. One explicit confirmation covers one machine only.
If any selected item or the preview is stale on receipt, nothing queues.

The controller delivers one small, independently validated grant per poll,
through the existing connector protocol. It does not replace, remove or
automatically update files. If a destination fills before placement, the
connector skips it and the rest of the batch can continue. The review
shows a result per skill; a missing receipt is not counted as a confirmed
addition. Leaving Follow Core invalidates waiting work and uncommitted grants.

The migration retains prior single-skill receipts without replaying old
in-flight work. Older single-skill requests still work; connectors already
supporting manual add need no new protocol. No live machines are enrolled
or changed by this work.

The two-connector Linux pilot uses separate UTS hostnames and temporary
homes. With the backup source stopped, a reviewed batch added one pinned
skill and skipped a late-occupied destination. An independently edited
skill was refused by the review API. Browser fixtures at 320, 390 and
1440 px cover selection, a stale submission, and a mixed result, with
light/dark, touch, keyboard and a read-only account.
