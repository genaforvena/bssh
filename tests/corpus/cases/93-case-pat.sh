for w in abc aXc 123 '-x'; do
  case $w in
  a?c) echo "q:$w" ;;
  [0-9]*) echo "d:$w" ;;
  -*) echo "dash:$w" ;;
  *) echo "o:$w" ;;
  esac
done
