# U-Boot runs this only in the two-copy test layout. One copy is known good. A new
# copy gets two starts, counted here before Linux runs, then the good one returns.
# The Green's U-Boot has no setexpr, so the countdown is spelled out.
# One checksummed sector holds good, try and left. /good.env is the spare for good.
setenv addr ${pxefile_addr_r}
setenv good a
if load ${devtype} ${devnum}:${distro_bootpart} ${addr} /good.env; then env import -t ${addr} ${filesize} good; fi
setenv try none
setenv left 0
setenv next none
${devtype} dev ${devnum}
if ${devtype} read ${addr} 8c8000 1; then env import -c ${addr} 200 good try left; fi
if test "${good}" != b; then setenv good a; fi
if test "${left}" = 2; then setenv next 1; fi
if test "${left}" = 1; then setenv next 0; fi
if test "${try}" != a && test "${try}" != b; then setenv next none; fi
setenv slot ${good}
setenv trial
if test "${next}" != none; then
    setenv left ${next}
    # Read it back: a start that cannot be counted must not be tried.
    if env export -c -s 200 ${addr} good try left && ${devtype} write ${addr} 8c8000 1 && ${devtype} read ${kernel_addr_r} 8c8000 1 && cmp.b ${addr} ${kernel_addr_r} 200; then setenv slot ${try}; setenv trial green.trial=1; fi
fi
# The last two only matter if the good copy's files cannot be read.
for s in ${slot} ${good} a b; do
    echo "JenerOS: starting copy ${s}"
    setenv args
    if load ${devtype} ${devnum}:${distro_bootpart} ${addr} /${s}/args.env; then env import -t ${addr} ${filesize} args; fi
    setenv bootargs "${args} green.slot=${s} ${trial}"
    if test -n "${args}" && load ${devtype} ${devnum}:${distro_bootpart} ${kernel_addr_r} /${s}/Image && load ${devtype} ${devnum}:${distro_bootpart} ${fdt_addr_r} /${s}/green.dtb && load ${devtype} ${devnum}:${distro_bootpart} ${ramdisk_addr_r} /${s}/initrd; then booti ${kernel_addr_r} ${ramdisk_addr_r}:${filesize} ${fdt_addr_r}; fi
    setenv trial
done
