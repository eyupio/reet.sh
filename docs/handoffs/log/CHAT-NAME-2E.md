## CHAT-NAME-2E: Call the chat interface Chat, keep Gaffer for the assistant (19 December 2026)

Found in the stage 2D journey review ([SIMPLICITY-2D](SIMPLICITY-2D.md)): Start an agent offered **Gaffer** next to
the agent's TUI, while the session lists said Chat, and the same word names the assistant behind Ask Gaffer. A new
person read "Gaffer" as the assistant taking over the session. The owner chose to rename the interface option to Chat.

- Every control that chooses or shows how a session opens now says **Chat**: Start an agent's Session choice and its
  hints, the launch bar slot and its tooltip, the planning composer's Opens in, the session screen's pill and switch,
  the switch confirmation, the account page's group *Chats still being verified* and the native chat labels (Claude
  Code chat, Codex chat). Refusals in `agentLaunch.ts`, `launchBar.ts`, `sessions.ts` and `chatAdapter.ts` say "a chat".
- Unchanged on purpose: the assistant (the Gaffer dialog, Ask Gaffer, Gaffer settings, the desk bar's Gaffer button,
  Gaffer's follow-up chip), saved Gaffer chats, the API's `chat` mode, and code identifiers.
- Still saying Gaffer for the interface, for whoever owns the terminology: refusal text from the Go server
  (`internal/*`), doc headings and their anchors (`docs/structured-sessions.md` "Agents in Gaffer"), and older
  handoff entries. The doc's opening line now says the app labels it Chat.

No behaviour, request body, permission or stored preference changed; only words.

Checked: Svelte checks, 156 unit test files, and the sessions, chat, launch, launch-options, session-board, account,
phone-dialogs and start-agent browser suites, with their expected text updated.
