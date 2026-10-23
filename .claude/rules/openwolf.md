---
description: OpenWolf protocol enforcement, active on all files
globs: **/*
---

- Read CONTRIBUTING.md for the shared multi-computer, multi-account and multi-tool workflow (R-1021-09); use docs/handoffs/TEMPLATE.md for task handoffs. GitHub origin (https://github.com/SKYMIRRORA/orafo.git) is the primary remote, master is the main branch, and gitee retains the original repository. Follow the authorized repo-local migration steps and audit legacy branch upstreams; do not change credentials, reset worktrees, or affect running deployments. Keep the R-1020-40 handoff workflow; parallel branches remain a conditional plan.

- To locate a symbol or file, run `openwolf find <name>` first (ranked shortlist, under 1k tokens). For one file's description and symbol ranges: `openwolf find --file <path>`. Never read .wolf/anatomy.md whole; it is an index.
- Check .wolf/cerebrum.md Do-Not-Repeat list before generating code (grep "## Do-Not-Repeat"); after a user correction, update cerebrum.md immediately.
- When OpenWolf hooks are installed, do NOT manually update .wolf/anatomy.md or .wolf/memory.md; the hooks maintain them. Without hooks, follow the manual-maintenance exception in .wolf/OPENWOLF.md.
- BEFORE fixing any bug: run `openwolf bug search "<error>"` or grep .wolf/buglog.json. AFTER fixing one: log it there (error_message, root_cause, fix, tags).
- When resuming a session, read .wolf/STATUS.md first; regenerate it with /handoff when a quest finishes.
