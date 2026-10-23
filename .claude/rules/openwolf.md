---
description: OpenWolf protocol enforcement, active on all files
globs: **/*
---

- Read CONTRIBUTING.md for the shared multi-computer, multi-account and multi-tool workflow (R-1021-09 / R-1023-02); use docs/handoffs/TEMPLATE.md for task handoffs. GitHub origin (https://github.com/SKYMIRRORA/orafo.git) is the only daily fetch/push remote, master is the main branch, remote.pushDefault=origin and push.default=simple. Keep the original Gitee repository and gitee refs for history and explicitly requested legacy recovery, but do not push, automatically fall back or dual-sync to Gitee. Follow the safe rename migration rather than blindly relabeling old refs with set-url; retain and audit legacy branch upstreams.

- The confirmed Git identity is skymirrora / hrqqianye@163.com. R-1023-03 on 2026-10-23 applies the user-authorized repository-local name/email in this shared checkout; global configuration and credentials remain unchanged. Other clones must verify their own configuration. Keep the earlier source-clone receipt as history. The user also authorizes backing up, integrating pending source changes and resolving the original conflict under the R03 handoff; do not affect running deployments. Keep the R-1020-40 workflow; parallel branches remain conditional.

- To locate a symbol or file, run `openwolf find <name>` first (ranked shortlist, under 1k tokens). For one file's description and symbol ranges: `openwolf find --file <path>`. Never read .wolf/anatomy.md whole; it is an index.
- Check .wolf/cerebrum.md Do-Not-Repeat list before generating code (grep "## Do-Not-Repeat"); after a user correction, update cerebrum.md immediately.
- When OpenWolf hooks are installed, do NOT manually update .wolf/anatomy.md or .wolf/memory.md; the hooks maintain them. Without hooks, follow the manual-maintenance exception in .wolf/OPENWOLF.md.
- BEFORE fixing any bug: run `openwolf bug search "<error>"` or grep .wolf/buglog.json. AFTER fixing one: log it there (error_message, root_cause, fix, tags).
- When resuming a session, read .wolf/STATUS.md first; regenerate it with /handoff when a quest finishes.
