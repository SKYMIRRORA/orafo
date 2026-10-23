---
description: OpenWolf protocol enforcement, active on all files
globs: **/*
---

- Read CONTRIBUTING.md for the shared multi-computer, multi-account and multi-tool workflow (R-1021-09 / R-1023-02); use docs/handoffs/TEMPLATE.md for task handoffs. GitHub origin (https://github.com/SKYMIRRORA/orafo.git) is the only daily fetch/push remote, master is the main branch, remote.pushDefault=origin and push.default=simple. Keep the original Gitee repository and gitee refs for history and explicitly requested legacy recovery, but do not push, automatically fall back or dual-sync to Gitee. Follow the safe rename migration rather than blindly relabeling old refs with set-url; retain and audit legacy branch upstreams.

- The confirmed Git identity is skymirrora / hrqqianye@163.com. This shared repository still has no persistent user.name/email; another independent clone's configured-identity receipt does not apply here. Use the confirmed command-scoped identity when needed; do not persist identity, change credentials/global configuration, reset worktrees, or affect running deployments in this task. See docs/handoffs/R-1023-02-github-default.md for that independent clone's scope. Keep the R-1020-40 handoff workflow; parallel branches remain a conditional plan.

- To locate a symbol or file, run `openwolf find <name>` first (ranked shortlist, under 1k tokens). For one file's description and symbol ranges: `openwolf find --file <path>`. Never read .wolf/anatomy.md whole; it is an index.
- Check .wolf/cerebrum.md Do-Not-Repeat list before generating code (grep "## Do-Not-Repeat"); after a user correction, update cerebrum.md immediately.
- When OpenWolf hooks are installed, do NOT manually update .wolf/anatomy.md or .wolf/memory.md; the hooks maintain them. Without hooks, follow the manual-maintenance exception in .wolf/OPENWOLF.md.
- BEFORE fixing any bug: run `openwolf bug search "<error>"` or grep .wolf/buglog.json. AFTER fixing one: log it there (error_message, root_cause, fix, tags).
- When resuming a session, read .wolf/STATUS.md first; regenerate it with /handoff when a quest finishes.
