for x in apple banana cherry; do
	case $x in
	apple | kiwi) echo fruit:$x ;;
	b*) echo b-word:$x ;;
	*) echo other:$x ;;
	esac
done
