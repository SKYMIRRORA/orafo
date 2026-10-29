#!/bin/bash
# Only called by a host helper after validating this task's Docker labels,
# private cgroup/PID namespaces, and absence of host cgroup/socket mounts.
set -eu
case "${ORAFO_OWNED_LAUNCHER:-}" in sandbox-python-20261021|sandbox-extended-20261021) ;; *) exit 1 ;; esac
test -f /python-profile.json
test "$(stat -fc %T /sys/fs/cgroup)" = cgroup2fs
mount -o remount,rw /sys/fs/cgroup
mkdir -p /sys/fs/cgroup/launcher
# Snapshot first: migrating while reading cgroup.procs can skip entries.
mapfile -t ownedpids < /sys/fs/cgroup/cgroup.procs
for pid in "${ownedpids[@]}"; do
  if test -d "/proc/$pid"; then echo "$pid" > /sys/fs/cgroup/launcher/cgroup.procs; fi
done
echo '+cpu +memory +pids' > /sys/fs/cgroup/cgroup.subtree_control
grep -q memory /sys/fs/cgroup/cgroup.subtree_control
