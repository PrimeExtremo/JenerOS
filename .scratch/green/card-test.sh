#!/bin/bash
set -eu
helper='[OS]/green/green-card'
dir=$(mktemp -d)
trap 'rm -f "$dir/file"; rmdir "$dir"' EXIT
file=$dir/file
check() {
    local status=0 output
    output=$(bash "$helper" parse "$file" 2>&1) || status=$?
    [[ $status == "$1" && -z $output ]] || { echo "Parser case failed at line $2" >&2; exit 1; }
}
check 1 "$LINENO"
file=$dir
check 2 "$LINENO"
file=$dir/file
for good in 'code=000000' 'code=123456\n' '\xef\xbb\xbfcode=012345\r\n' 'welcome\r\ncode=999999\r\n'; do
    printf '%b' "$good" > "$file"
    check 0 "$LINENO"
done
for bad in '' 'code=' 'code=12345' 'code=1234567' 'code=12a456' 'code=123456 ' ' code=123456' 'code=123\000456' 'code=123456\ncode=123456'; do
    printf '%b' "$bad" > "$file"
    check 1 "$LINENO"
done
printf '%4097s' '' > "$file"
check 2 "$LINENO"
bash "$helper" template > "$file"
grep -q '^code=' "$file"
check 1 "$LINENO"
echo 'Green plain file parser checks passed.'
# Exercise the write path with a plain directory and no device operations.
mnt=$dir
tmp=$mnt/JSETUP.TMP
file=$mnt/JENEROS-SETUP.txt
trap 'rm -f "$dir/file" "$file" "$tmp" "$dir/events"; rmdir "$dir"' EXIT
source <(sed -n '1,/^case /{ /^case /!p; }; /^note()/p' "$helper")
boot=fake opts=fake
mount() { echo mount >> "$dir/events"; }
umount() { exit 1; }
sync() { echo "sync ${2##*/}" >> "$dir/events"; }
fail() { echo "$1" >&2; exit 1; }
exercise() {
    action=$1
    : > "$dir/events"
    source <(sed -n '/^write=no$/,/^umount /{ /^umount /!p; }' "$helper")
}
rm -f "$file"
exercise prepare
parse "$file" # a missing file comes back with a usable code
template '' > "$file"
exercise prepare
parse "$file"
[[ $(cat "$dir/events") == $'mount\nsync JSETUP.TMP\nsync JENEROS-SETUP.txt' ]]
echo stale > "$tmp"
exercise prepare
[[ ! -e $tmp ]]
exercise clear
note | cmp - "$file"
exercise clear
[[ ! -s $dir/events && ! -e $tmp ]]
echo 'Green card cleanup checks passed.'
