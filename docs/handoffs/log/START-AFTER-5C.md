## START-AFTER-5C: "start after another" from work orders, MCP and templates (28 December 2026)

What [START-AFTER-5A](START-AFTER-5A.md) left out. The person chose all three on 28 December 2026. The rules of waiting are
unchanged (`internal/gaffer/outcome_after.go`): only an earlier pipeline of the same outcome, by its exact title.

- **Work order:** `after: <pipeline title>` is a setting line of a pipeline. The parser refuses a title that is not above
  it. An order that `continues` an outcome may name a pipeline that outcome has, so there `WorkOrderAfterProblems` decides,
  in the page's check and in `reet_check_work_order`; `reet_add_pipelines` refuses it through `orderAfter`.
- **MCP:** `after` on each entry of `pipelines` in `reet_start_outcome` and `reet_add_pipelines`, also with a pathway. The
  check's `plan` gives it back. A pipeline blocked because the other stopped short now has `needs` in the reads, as the
  page already listed it under Waiting for you.
- **Template:** `GafferTemplatePipeline.After` holds the title. Saving turns the outcome's key into it; a launch turns it
  back. A pipeline the person started without the other is saved without it. The plan and the comparison of versions say it.
- **Page:** a pasted order's `after:` fills in **Starts**, which the person can change before approving.

**Changed for old orders:** a brief whose first line begins with `after:` or `after =`, in any letter case, was read as
prose and is now read as the setting, or refused with how to write it.

**Not done:** a pathway holds the stages of one pipeline, so it has nothing to order. Gaffer's own plan still cannot
propose it. A blocked pipeline is still released only by the person: no MCP tool does it. No real agent or machine was
used, and no microVM code was changed.
