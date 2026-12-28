C=https://console-api.auth.maintainerd.local; [ -n "$1" ] && T="$1"
grep -n "console" ngx/site.conf | head -5
