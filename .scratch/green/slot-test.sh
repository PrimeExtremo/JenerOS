#!/bin/bash
set -eu
dir=$(mktemp -d .scratch/green/slot.XXXXXXXX)
trap 'rm -rf -- "$dir"' EXIT
# Redirect only paths and device tests in disposable copies.
sed -e 's|/proc/cmdline|cmdline|g;s|/sys/|sys/|g;s|/run/|run/|g;s|/usr/lib/jeneros/green-slot|slot|g' \
    -e 's/-b \$found/-n "$found"/;s/-L \$port/-f $port/;s/SECONDS/clock/g' \
    -e '/> "\$fat\/good.env"/a\    cut_point env' \
    -e '/> "\$fat\/\$other\/args.env"/a\    cut_point args' \
    '[OS]/green/green-slot' > "$dir/slot"
sed -e '/^\. \/scripts/d;s|/proc/cmdline|cmdline|;s|/sys/|sys/|;s|/run/|run/|g;s|/ready-|ready-|g' \
    -e 's|/sbin/veritysetup|veritysetup|;s/-b "/-n "/g' '[OS]/green/mount-usr' > "$dir/init"
(
cd "$dir"
trap 'echo "slot test failed at $LINENO ($case_name)" >&2' ERR
case_name=setup
fat=run/green-slot
mkdir -p sys/class/net/{lo,eth0,wlan0} src "$fat" sys/class/block/mmcblk0p{2,3,5,6}
for p in 2:usr-a 3:hash-a 5:usr-b 6:hash-b; do
    echo "PARTNAME=green-${p#*:}" > "sys/class/block/mmcblk0p${p%:*}/uevent"
done
printf '%064d\n' 1 > src/usrhash
for f in Image initrd green.dtb usr.fs hash.fs; do echo new > src/"$f"; done
command dd if=/dev/zero of=empty bs=512 count=1 status=none
mkenvimage() {
    local body
    body=$(cat)
    { printf '%s\n' "$body" | tr '\n' '\0'; cat empty; } | head -c 508 > body
    { gzip -c < body | tail -c 8 | head -c 4; cat body; } > "$4"
}
for a in a b; do
    printf 'good=%s\nleft=0\ntry=none\n' "$a" | mkenvimage -s 512 -o ready-"$a" -
done
printf 'good=a\nleft=2\ntry=b\n' | mkenvimage -s 512 -o trial -
reset_card() {
    command rm -rf "$fat/a" "$fat/b"
    command mkdir "$fat/a" "$fat/b"
    for a in a b; do
        for f in Image initrd green.dtb; do echo old > "$fat/$a/$f"; done
        echo args=green.usrhash=abcd > "$fat/$a/args.env"
    done
    echo good=b > "$fat/good.env"
    echo green.slot=a green.usrhash=abcd > cmdline
    command cp ready-a main
    command cp ready-b spare
    echo old > usr
    echo old > tree
    : > sys/class/net/eth0/device
    : > sys/class/net/wlan0/device
    : > events
    fs=0 busy=1 locked=no mounted=no checked=no flushed=no fail_at=none
    clock=0 answer=1 calls=0 delay=0 stop=0 writes=0
}
cut_point() {
    writes=$((writes+1))
    echo "$1" >> events
    if (( writes == stop )); then trap - EXIT; exit 77; fi
}
flock() {
    if [[ $1 == -w ]]; then locked=yes; elif [[ $1 == -u ]]; then locked=no; fi
}
findmnt() {
    if [[ $1 == -no ]]; then echo /dev/mmcblk0p4; else return "$busy"; fi
}
fsck.vfat() {
    [[ $* == '-a /dev/mmcblk0p1' && $mounted == no && $locked == yes ]] || exit 90
    checked=yes
    return "$fs"
}
mount() {
    if [[ $2 == ext4 ]]; then [[ $fail_at != mount ]]; return; fi
    [[ $locked == yes ]] || exit 91
    mounted=yes
}
mountpoint() { [[ $mounted == yes ]]; }
umount() { mounted=no; }
sync() {
    if [[ ${1:-} == -f && $2 == "$fat" ]]; then flushed=yes; fi
    echo sync >> events
}
blkid() {
    local name
    read -r name < "sys/class/block/${6##*/}/uevent"
    echo "${name#*=}"
}
blockdev() { echo 10000; }
curl() {
    [[ $* == *'--max-time 4 '* ]] || exit 93
    clock=$((clock+delay))
    calls=$((calls+1))
    (( calls >= answer ))
}
sleep() { clock=$((clock+$1)); echo "$clock" > elapsed; }
veritysetup() { [[ $1 != "$fail_at" ]]; }
readlink() { echo /dev/mmcblk0p4; }
modprobe() { :; }
panic() { echo panic >> events; }
reboot() { echo reboot >> events; exit 0; }
dd() {
    local arg srcfile= dest= skip= seek=
    for arg; do
        case $arg in
            if=*) srcfile=${arg#if=} ;; of=*) dest=${arg#of=} ;;
            skip=*) skip=${arg#skip=} ;; seek=*) seek=${arg#seek=} ;;
        esac
    done
    case $srcfile in
        /dev/mmcblk0) case $skip in 9207808) srcfile=main ;; 9207809) srcfile=spare ;; *) exit 94 ;; esac ;;
        /dev/zero) srcfile=empty ;;
    esac
    case $dest in
        /dev/mmcblk0) case $seek in 9207808) dest=main ;; 9207809) dest=spare ;; *) exit 95 ;; esac ;;
        /dev/mmcblk0p5) dest=usr ;; /dev/mmcblk0p6) dest=tree ;;
        run/*) command cp "$srcfile" "$dest"; return ;;
        '') cat "$srcfile"; return ;;
        *) exit 96 ;;
    esac
    if [[ $case_name == install && $checked != yes ]]; then exit 97; fi
    command cp "$srcfile" "$dest"
    cut_point "$dest"
}
rm() {
    cmp -s spare empty || exit 99
    [[ $2 == "$fat/b" && $flushed == yes && $(<"$fat/good.env") == good=a ]] || exit 98
    command rm "$@"
    cut_point remove
}
mkdir() {
    command mkdir "$@"
    if [[ $1 == "$fat/b" ]]; then cut_point mkdir; fi
}
cp() {
    if [[ $# == 2 ]]; then command cp "$@"; return; fi
    local file
    for file in "${@:1:3}"; do command cp "$file" "$4"; cut_point "$file"; done
}
execute() {
    local expected=$1 status ROOT=fake rootmnt=fake
    shift
    set +e
    (
        trap - ERR EXIT
        if [[ $1 == init ]]; then source init; else source slot "$@"; fi
    ) > log 2>&1
    status=$?
    set -e
    if [[ $status != "$expected" ]]; then
        cat log events >&2
        echo "$case_name $* cut $stop got $status expected $expected" >&2
        exit 1
    fi
}
startable() {
    local f
    for f in args.env Image initrd green.dtb; do [[ -s $fat/$1/$f ]] || return 1; done
    if [[ $1 == b ]]; then
        [[ $(<usr) == "$(<tree)" && $(<usr) == "$(<"$fat/b/Image")" ]] || return 1
        if [[ $(<usr) == new ]]; then grep -q "$(<src/usrhash)" "$fat/b/args.env" || return 1; fi
    fi
}
prepare() {
    reset_card
    case $case_name in
        install) command cp trial main; fs=1 ;;
        health) echo green.slot=b green.trial=1 > cmdline; command cp empty spare ;;
        init) fail_at=open ;;
    esac
}
for case_name in install health back init; do
    prepare
    execute 0 "$case_name" src
    case $case_name in
        install) cmp trial main; cmp empty spare; startable b ;;
        health) cmp ready-b main; cmp ready-a spare ;;
        back) cmp trial main ;;
        init) cmp ready-b main; cmp empty spare; [[ $(<events) == $'main\nsync\nspare\nsync\nreboot' ]] ;;
    esac
    count=$(grep -vcE '^(sync|reboot)$' events)
    for ((n=1; n<=count; n++)); do
        prepare
        stop=$n
        execute 77 "$case_name" src
        if cmp -s main ready-a; then startable a
        elif cmp -s main ready-b; then startable b
        else cmp main trial; startable a; startable b; fi
        if ! cmp -s spare empty; then
            if cmp -s spare ready-a; then startable a; else cmp spare ready-b; startable b; fi
        fi
        if [[ $case_name == init ]]; then cmp main ready-b; fi
    done
    echo "$case_name passed $count cuts"
done
case_name=health
prepare
answer=140
execute 0 health
cmp ready-b main
prepare
answer=999 delay=4
execute 1 health
(( $(<elapsed) >= 276 && $(<elapsed) < 300 ))
cmp ready-a main
prepare
command rm sys/class/net/eth0/device
execute 1 health
cmp ready-a main
prepare
command rm sys/class/net/eth0/device
command mkdir -p sys/class/net/enp1s0
: > sys/class/net/enp1s0/device
execute 0 health
command rm sys/class/net/enp1s0/device
prepare
command rm "$fat/a/Image"
execute 0 health
cmp empty spare
case_name=back
for f in args.env Image initrd green.dtb; do
    prepare
    command rm "$fat/b/$f"
    execute 1 back
    cmp ready-a main
done
case_name=install
prepare
echo green.slot=b > cmdline
execute 1 back
echo green.slot=b green.trial=1 > cmdline
execute 1 back
execute 1 install src
[[ ! -s events ]]
prepare
fs=2
execute 1 install src
[[ ! -s events ]]
prepare
busy=0
execute 1 install src
[[ ! -s events ]]
prepare
fs=0 fail_at=verify
execute 1 install src
grep -q 'veritysetup verify failed' log
cmp ready-a main
cmp empty spare
prepare
command cp ready-b main
command rm "$fat/b/Image"
execute 0 install src
cmp trial main
startable b
case_name=init
prepare
echo green.usrhash=abcd > cmdline
execute 1 init
[[ $(<events) == panic ]]
prepare
echo green.slot=a green.usrhash=abcd green.trial=1 > cmdline
execute 1 init
[[ $(<events) == panic ]]
prepare
fail_at=mount
execute 0 init
cmp ready-b main
cmp empty spare
echo green.slot=b green.usrhash=abcd > cmdline
: > events
execute 1 init
[[ $(<events) == panic ]]
command cp ready-b spare
: > events
execute 1 init
[[ $(<events) == panic ]]
echo 'Green slot checks passed.'
)
