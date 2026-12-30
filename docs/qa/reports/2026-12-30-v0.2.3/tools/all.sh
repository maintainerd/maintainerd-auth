# the final pass on the build in /tmp/film/auth: every scenario from an empty database, results in final/results.jsonl
export TZ=Asia/Manila; cd /tmp/film; O=/tmp/lib/all3.txt; :> $O; :> hook.log
g(){ grep -E "^(FAIL|==|     )|PAGEERROR"; }
bash fdb.sh new >/dev/null 2>&1
bash runf.sh 01 02 03 04 05 06 >> $O 2>&1
echo "# 08" >> $O; bash fdb.sh load 05 >/dev/null 2>&1; sleep 31; T=560 bash go.sh iso f08.mjs </dev/null | g >> $O
echo "# 09" >> $O; bash fdb.sh load 05 >/dev/null 2>&1; sleep 31; T=580 bash go.sh iso f09.mjs </dev/null | g >> $O
export PART THEME; for x in light dark tabs zoom keys records; do echo "# $x" >> $O; bash fdb.sh load 05 >/dev/null 2>&1; sleep 31; case $x in light|dark) PART=look; THEME=$x;; *) PART=$x;; esac; T=3000 bash go.sh iso f07.mjs </dev/null | g >> $O; done
echo "# upgrade" >> $O; bash up4.sh 2>&1 | grep -E "^(FAIL|PASS)" >> $O
echo ALLDONE >> $O
