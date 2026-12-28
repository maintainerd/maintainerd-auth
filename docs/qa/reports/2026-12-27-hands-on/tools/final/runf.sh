# runf.sh 02 03 ... : each part on the snapshot of the one before
cd /tmp/film; export SETUP=$(grep -oE 'SETUP_BOOTSTRAP_TOKEN=[^ ]+' run.sh | cut -d= -f2)
for n in "$@"; do p=$(printf %02d $((10#$n-1))); if [ $n = 01 ]; then bash fdb.sh new >/dev/null 2>&1; else bash fdb.sh load $p >/dev/null 2>&1; fi
T=560 bash go.sh iso f$n.mjs </dev/null | grep -E "^(FAIL|==|     )|PAGEERROR"; bash fdb.sh save $n >/dev/null; done
