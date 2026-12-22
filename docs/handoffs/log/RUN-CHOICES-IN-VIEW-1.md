## RUN-CHOICES-IN-VIEW-1: Who decides and how it merges, open on the review page (22 December 2026)

A finding from checkpoint C's trial: three outcomes in a row started on **Gaffer decides** and **Merges by itself when green**,
from saved Gaffer settings, although the person meant neither. Both sat behind a small **Change** link on the review page. The
person asked for them to be part of the wizard and easier to reach.

Asked how, they chose all three choices always open on that page, rather than a step of its own or one combined preset.
`runChoices` in `GafferOutcome.svelte` draws **Approvals**, **When a stage stops** (**I decide** / **Gaffer decides**) and
**Merge** (**Wait for me** / **By itself when green**), on the sheet, the full review and a template start. A template still
carries its own merge choice. **Change** keeps limits, reports and trust.

What is sent and where the choices start from are unchanged: saved settings still preselect them. Pipelines added to a running
outcome keep that outcome's settings.

Tests: `work-order.e2e.mjs` and `gaffer-outcome.e2e.mjs`.
