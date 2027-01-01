# Reporting a vulnerability

Use [Report a vulnerability](https://github.com/aaryapatel9/StepPrint/security/advisories/new) for private disclosure. Include the StepPrint commit, OS, Codex version, expected behavior, and a minimal synthetic example. Keep exploit details out of issues, PRs and Discussions. Never upload a real database, unmasked transcript, token or customer file. If a credential was exposed, revoke it at its provider.

Development focuses on main before v1. The maintainer can coordinate a fix and disclosure with the reporter through the advisory.

## Trust boundaries

StepPrint runs hook commands with local user privileges. Review the executable path and every hook before trusting a repository. A changed binary or configuration can change what executes. Keep the installation and data directory private.

Redaction is best effort. Commands, output, file snapshots, paths and Git metadata can reveal sensitive information. Limit retention, inspect exports and protect backups separately. SQLite deletion cannot guarantee forensic erasure. Anyone with write access to the store can alter the history.

StepPrint records delivered hooks. A missing hook, concurrent edit or subprocess can leave gaps. It cannot enforce permissions, prove who changed a file, or establish that no data left the machine.
