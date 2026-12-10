# Each side of a pipeline runs in its own subshell: a variable set there is
# lost, and ! negates the pipeline status.
x=0
echo hi | { read y; x=1; }
echo "x=$x y=${y-unset}"
! false
echo "not false=$?"
! true
echo "not true=$?"
false | true
echo "pipe=$?"
true | false
echo "pipe=$?"
