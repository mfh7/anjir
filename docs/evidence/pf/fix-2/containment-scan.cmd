# name: containment-scan
# utc: 20261020T010858Z
# cwd: /private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix2
# bound: 300s
# command:
sh -c echo "== HOME top level newer than run start =="; find "$HOME" -maxdepth 1 -newermt "2026-10-20 07:20" -print; echo "== /private/tmp top level newer than run start (excluding this scratchpad) =="; find /private/tmp -maxdepth 1 -newermt "2026-10-20 07:20" -print; echo "== this scratchpad, one level down =="; find /private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad -maxdepth 1 -newermt "2026-10-20 07:20" -print
# name: containment-scan
# utc: 20261020T010858Z (start 20261020T010858Z)
# exit: 0
# command:
sh -c echo "== HOME top level newer than run start =="; find "$HOME" -maxdepth 1 -newermt "2026-10-20 07:20" -print; echo "== /private/tmp top level newer than run start (excluding this scratchpad) =="; find /private/tmp -maxdepth 1 -newermt "2026-10-20 07:20" -print; echo "== this scratchpad, one level down =="; find /private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad -maxdepth 1 -newermt "2026-10-20 07:20" -print
# output: .devrun/pf/dev/containment-scan.out
