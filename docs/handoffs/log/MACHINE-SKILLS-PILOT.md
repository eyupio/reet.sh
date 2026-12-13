# Back up, pin and add a skill while the source is offline

The pilot runs a real local controller and two separate Linux connector
processes whose homes and enrolments are distinct. It uses the same HTTP
endpoints as the Machines and Skills UI. It does not touch a live controller,
connectors, machine configuration or real user data.

Verified: Backup only can review and save a private revision without local
write permission. The source connector stops before the revision is pinned
and manually added on the destination. Bytes and executable mode match;
a deliberately excluded fixture file never arrives. A later local edit
shows Needs review, is refused by the add API, and survives another poll.
Saving a backup or changing Core alone installs nothing.

Run the portable process test on Linux:

    go test ./internal/scan -run '^TestSkillsPilotBackupToCore$' -count=1

If unprivileged user and UTS namespaces are available, also run:

    REET_SKILLS_PILOT_UTS=1 go test ./internal/scan -run '^TestSkillsPilotBackupToCore$' -count=1

The namespace variant gives each connector a separate OS hostname but still
shares a kernel. This is not evidence for separate physical hosts, macOS, or
a real mobile browser. No automatic writes, replacements or removals were
added. Next UX step: review several absent pins together for one machine;
keep matching copies and local divergences outside the batch.
