# A leading literal dot lets a wildcard match a leading dot, and the `.` and
# `..` entries too, as sh does: `.*` lists `.`, `..` and the hidden files,
# while `*`, `?*` and `[.]*` still skip them. bssh used to list neither `.`
# nor `..`, and let `[.]*` and `?hidden` match hidden files.
mkdir d
cd d || exit 1
touch .hidden visible
printf '%s\n' .*
printf '%s\n' .?*
printf '%s\n' ..*
printf '%s\n' .[x]*
printf '%s\n' *
printf '%s\n' [.]*
printf '%s\n' ?hidden
printf '%s\n' .*x
