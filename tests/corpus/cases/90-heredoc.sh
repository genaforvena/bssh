cat <<'INNER'
  keep $HOME and \ backslash
INNER
cat <<-TAB
	tabbed
	TAB
cat <<PLAIN
plain $((1+2)) `echo bt`
PLAIN
