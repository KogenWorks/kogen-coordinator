# Build lock

- LCK-1 While one owner holds the Build lock, another acquire reports it held, with the owner's pid.
- LCK-2 A released lock can be acquired again.
- LCK-3 Asking whether a lock is held does not take it.
- LCK-4 The lock of a killed owner is free.
- LCK-5 A pid file left by a process that no longer runs is removed as stale.
- LCK-6 A Build in a locked repository is refused as `environment/build_running`.

# Build commit

- CMT-1 The commit holds the reviewed tree on the start commit, with the Intent title and one `Kogen-Intent` trailer.
- CMT-2 A commit whose tree a hook changed is undone.
- CMT-3 A failing hook leaves HEAD where it was and reports `environment/commit_failed`.
- CMT-4 The commit message file is private and is removed afterwards.
- CMT-5 A commit whose hook removed the Intent trailer is undone.
- CMT-6 A symbolic link at the message file path is refused and left as it is.
- CMT-7 A rejecting commit-msg hook is reported before any commit, as `environment/commit_rejected`.
- CMT-8 A hook that does not end is stopped at the commit bound.
