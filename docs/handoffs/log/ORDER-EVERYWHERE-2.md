## ORDER-EVERYWHERE-2: a pasted work order goes to Factory's review from every page (29 December 2026)

What [ORDER-ANYWHERE-2B](ORDER-ANYWHERE-2B.md) left out. Start an agent opened from Sessions, a machine, a project under
Machines or a desk refused a pasted work order. It now offers **Review the work order**, as Home does.

- `StartAgentDialog` takes `onworkorder`, the name the launch bar and the backlog's composer use. `App.svelte` passes it down
  only to accounts that have Factory. Save for later stays Home's, as the board is there.
- `App.svelte` opened Factory in the same document from Home only. The layout, title and current tab of Sessions, Machines and
  Desks were fixed when the page loaded; they now stand aside while the address is `/factory`. That page is taken down, and
  Back builds it again from its address, with the focus on the page.
- The words stay in memory, never in the address or in storage. They are shown only to the account that carried them.
- Back on a plan being edited keeps the draft whichever page it was opened from (`Factory.svelte` knew only `/`).
- After a reload on Factory, Back stays in the same document, which never had the earlier page: Home was blank. The page is
  now loaded afresh. A plan in hand is asked about once: the form goes before the page is loaded, or the browser would ask a
  second time.

**Not done:** Back returns to the page, not to the filled-in form. An ordinary prompt cannot be saved for later or delivered as
a reviewed change from these pages. After a reload the pasted words are gone, as from Home. No launch
request, permission, approval, server or machine code changed.
