## TAG-CLEANUP-1: Renaming and deleting a tag share one rule for removing its row (25 December 2026)

**What changed.** `RenameTagFor` and `DeleteTagFor` in `internal/store/store_tidy.go` each held the same nested copy of
"remove the global tag row when no account's skills and no curated topic use it". Both now call `deleteUnusedTagTx`.
Nothing behaves differently, so there is no changelog fragment.

**Why.** Tag rows are shared between accounts. A rule changed in one copy and missed in the other could take a tag from
somebody else, or leave rows behind.

**Worth knowing.** `MergeTags` and the topic clean-up in `store.go` delete tag rows under different rules and are left alone.

**Tests.** `TestATagRowGoesOnlyWhenNoAccountAndNoTopicUsesIt` covers delete and rename with the tag used by nobody else, by
another account and by a topic. It passes on the old code too, and its topic cases fail with the topic check removed.

**Checked:** `go vet` for `internal/store`, `internal/api` and `cmd`, and `go test ./internal/store/`.

**Not checked:** the whole suite and the web checks here; no web code changed, and CI runs both.
