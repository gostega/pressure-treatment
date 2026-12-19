package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gostega/pressure-treatment/target"
)

// Media are a target's removable drives (ADR 0012): each a raw libvirt
// volume, attached to the box's USB (or SATA) bus, given one partition and a
// filesystem as a shop-bought drive has, and mounted at /media/<user>/<label>
// as a desktop would mount it, before anything of the adopter's is copied
// in. After the run each medium's listing, and the files the target keeps,
// are copied to <run>/vm/media/<id>/. The volumes go with the box.

// mediaPool is the libvirt storage pool media volumes are made in: the one
// vagrant-libvirt already uses, so qemu can read them without this host's
// home directory being opened to it.
const mediaPool = "default"

// MediaDir is where a run's media evidence is: <run>/vm/media/<id>/.
func MediaDir(runDir string) string { return filepath.Join(runDir, "vm", "media") }

// MediumSerial is the disk serial a medium is attached with, by which the box
// finds it. Serials are what a real drive's udev names come from.
func MediumSerial(id string) string { return "pt-" + id }

// partType is the MBR partition type a shop would format a drive with.
func partType(fs string) string {
	switch fs {
	case "vfat":
		return "c" // W95 FAT32 (LBA)
	case "exfat":
		return "7" // HPFS/NTFS/exFAT
	}
	return "83" // Linux
}

// prepareScript partitions, formats and mounts one medium on the box, as
// root. Its arguments are the serial, the filesystem, the label and the
// user the mount belongs to.
const prepareScript = `set -eu
serial=$1 fs=$2 label=$3 user=$4 ptype=$5
dev=
for i in $(seq 1 100); do
  dev=$(lsblk -dnro NAME,SERIAL | awk -v s="$serial" '$2==s {print $1; exit}')
  [ -n "$dev" ] && break
  sleep 0.2
done
[ -n "$dev" ] || { echo "no disk with serial $serial" >&2; exit 1; }
printf 'type=%s\n' "$ptype" | sfdisk -q "/dev/$dev"
udevadm settle
part=/dev/${dev}1
case "$fs" in
  vfat)  mkfs.vfat -F 32 -n "$label" "$part" >/dev/null ;;
  exfat) mkfs.exfat -L "$label" "$part" >/dev/null ;;
  ext4)  mkfs.ext4 -q -L "$label" "$part" ;;
esac
mnt=/media/$user/$label
mkdir -p "$mnt"
case "$fs" in
  ext4) mount "$part" "$mnt"; chown "$user:$user" "$mnt" ;;
  *)    mount -o "uid=$(id -u "$user"),gid=$(id -g "$user"),umask=022" "$part" "$mnt" ;;
esac
echo "$serial /dev/$dev $part $fs $label $mnt"
`

// attachMedia makes, attaches and prepares every medium.
func (b *box) attachMedia(media []target.Medium) error {
	for i, m := range media {
		vol := b.name + "-" + m.ID + ".img"
		if out, err := exec.Command("virsh", "-c", libvirtURI, "vol-create-as", mediaPool, vol, m.Size, "--format", "raw").CombinedOutput(); err != nil {
			return fmt.Errorf("vol-create-as %s: %v: %s", vol, err, out)
		}
		b.vols = append(b.vols, vol)
		path, err := exec.Command("virsh", "-c", libvirtURI, "vol-path", "--pool", mediaPool, vol).Output()
		if err != nil {
			return fmt.Errorf("vol-path %s: %w", vol, err)
		}
		dev := "sd" + string(rune('a'+i))
		if b.disks == nil {
			b.disks = map[string]disk{}
		}
		b.disks[m.ID] = disk{path: strings.TrimSpace(string(path)), dev: dev, bus: m.Bus}
		if err := b.plug(m.ID); err != nil {
			return err
		}
		script := "sudo bash -s " + strings.Join([]string{
			shellQuote(MediumSerial(m.ID)), shellQuote(m.FS), shellQuote(m.Label), VMUser, partType(m.FS)}, " ")
		if err := b.ssh("vagrant", strings.NewReader(prepareScript), nil, script); err != nil {
			return fmt.Errorf("prepare %s: %w (see %s)", m.ID, err, b.log.Name())
		}
		fmt.Fprintf(b.log, "pt: medium %s: %s %s %s on %s\n", m.ID, m.Size, m.FS, m.Label, m.Bus)
	}
	return nil
}

// disk is how one medium is attached, so it can be pulled and put back.
type disk struct{ path, dev, bus string }

// plug attaches a medium's volume to the running box, by its serial.
func (b *box) plug(id string) error {
	d := b.disks[id]
	args := []string{"-c", libvirtURI, "attach-disk", b.name, d.path, d.dev,
		"--targetbus", d.bus, "--subdriver", "raw", "--serial", MediumSerial(id), "--live"}
	if out, err := exec.Command("virsh", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("attach %s: %v: %s", id, err, out)
	}
	return nil
}

// readyScript exits 0 when the medium with a given serial is in the PC and
// carries a file at the given path on any of its mounted filesystems.
const readyScript = `serial=$1 rel=$2
dev=$(lsblk -dnro NAME,SERIAL | awk -v s="$serial" '$2==s {print $1; exit}')
[ -n "$dev" ] || exit 1
for p in $(lsblk -nro PATH "/dev/$dev"); do
  for m in $(findmnt -nro TARGET -S "$p"); do
    m=$(printf '%b' "$m")
    [ -e "$m/$rel" ] && exit 0
  done
done
exit 1
`

// ejectScript flushes and unmounts every filesystem of the medium with a
// given serial, as a desktop does when a drive is taken: the mount points
// go, and nothing the adopter wrote is left unwritten.
const ejectScript = `serial=$1
dev=$(lsblk -dnro NAME,SERIAL | awk -v s="$serial" '$2==s {print $1; exit}')
[ -n "$dev" ] || exit 0
sync
for p in $(lsblk -nro PATH "/dev/$dev"); do
  for m in $(findmnt -nro TARGET -S "$p"); do
    umount -l "$(printf '%b' "$m")" || true
  done
done
`

// watchUnplug pulls each medium with UnplugWhen out of the box once the
// adopter has put that file on it, until ctx ends. It returns the ids it
// pulled, once ctx has ended. The adopter sees the drive go as a pulled USB
// drive goes; the time and the file that triggered it are kept in
// MediaDir/<id>/unplugged.txt.
func (b *box) watchUnplug(ctx context.Context, media []target.Medium, every time.Duration) <-chan []string {
	done := make(chan []string, 1)
	go func() {
		var pulled []string
		waiting := map[string]target.Medium{}
		for _, m := range media {
			if m.UnplugWhen != "" {
				waiting[m.ID] = m
			}
		}
		t := time.NewTicker(every)
		defer t.Stop()
		for len(waiting) > 0 {
			select {
			case <-ctx.Done():
				done <- pulled
				return
			case <-t.C:
			}
			for id, m := range waiting {
				if b.ssh("vagrant", strings.NewReader(readyScript), io.Discard, "sudo bash -s "+shellQuote(MediumSerial(id))+" "+shellQuote(m.UnplugWhen)) != nil {
					continue
				}
				_ = b.ssh("vagrant", strings.NewReader(ejectScript), nil, "sudo bash -s "+shellQuote(MediumSerial(id)))
				out, err := exec.Command("virsh", "-c", libvirtURI, "detach-disk", b.name, b.disks[id].dev, "--live").CombinedOutput()
				if err != nil {
					fmt.Fprintf(b.log, "pt: medium %s: unplug: %v: %s\n", id, err, out)
					continue
				}
				delete(waiting, id)
				pulled = append(pulled, id)
				dir := filepath.Join(MediaDir(filepath.Dir(b.dir)), id)
				os.MkdirAll(dir, 0o755)
				note := fmt.Sprintf("unplugged %s, once %s was on it\n", time.Now().UTC().Format(time.RFC3339), m.UnplugWhen)
				os.WriteFile(filepath.Join(dir, "unplugged.txt"), []byte(note), 0o644)
				fmt.Fprintf(b.log, "pt: medium %s: %s", id, note)
			}
		}
		<-ctx.Done()
		done <- pulled
	}()
	return done
}

// replug puts pulled media back in, after the run, so their evidence can be
// copied off; collectMedia mounts them read-only.
func (b *box) replug(ids []string) {
	for _, id := range ids {
		if err := b.plug(id); err != nil {
			fmt.Fprintf(b.log, "pt: medium %s: replug for collection: %v\n", id, err)
		}
	}
	if len(ids) > 0 {
		_ = b.ssh("vagrant", nil, nil, "sudo udevadm settle; sleep 2")
	}
}

// findMountScript prints one line per filesystem on the medium with a given
// serial: "<device> <fstype> <label> <mountpoint>", the mount point last and
// possibly containing spaces. Each partition is one filesystem; a disk with
// no partitions (formatted whole) is one itself. Any the adopter left
// unmounted is mounted read-only at a directory of its own. "detached" means
// the disk is gone.
const findMountScript = `set -eu
serial=$1
dev=$(lsblk -dnro NAME,SERIAL | awk -v s="$serial" '$2==s {print $1; exit}')
[ -n "$dev" ] || { echo "detached" ; exit 0; }
parts=$(lsblk -nro PATH "/dev/$dev" | tail -n +2)
[ -n "$parts" ] || parts=/dev/$dev
n=0
for p in $parts; do
  n=$((n+1))
  m=$(findmnt -nro TARGET -S "$p" | head -1)
  m=$(printf '%b' "$m") # findmnt -r writes a space as \x20
  if [ -z "$m" ]; then
    m=/mnt/pt-collect/$serial-$n
    mkdir -p "$m"
    mount -o ro "$p" "$m" 2>/dev/null || continue
  fi
  fs=$(lsblk -dnro FSTYPE "$p"); label=$(lsblk -dnro LABEL "$p" | tr ' ' _)
  echo "$p ${fs:--} ${label:--} $m"
done
`

// mountLine splits one findMountScript line. The mount point is last and is
// kept whole, spaces and all.
func mountLine(line string) (dev, fs, label, mnt string, ok bool) {
	f := strings.SplitN(line, " ", 4)
	if len(f) != 4 || f[3] == "" {
		return "", "", "", "", false
	}
	return f[0], f[1], f[2], f[3], true
}

// collectMedia copies every medium's listing, and its files named in keep,
// to MediaDir. A medium the adopter reformatted or unmounted is still found
// by its serial; one it cannot read is recorded as such.
func (b *box) collectMedia(media []target.Medium, keep []string) {
	for _, m := range media {
		dir := filepath.Join(MediaDir(filepath.Dir(b.dir)), m.ID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			continue
		}
		var mounts bytes.Buffer
		if err := b.ssh("vagrant", strings.NewReader(findMountScript), &mounts, "sudo bash -s "+shellQuote(MediumSerial(m.ID))); err != nil {
			os.WriteFile(filepath.Join(dir, "medium.txt"), []byte("unreadable: "+err.Error()+"\n"), 0o644)
			continue
		}
		os.WriteFile(filepath.Join(dir, "medium.txt"), mounts.Bytes(), 0o644)
		var listing strings.Builder
		for n, line := range strings.Split(strings.TrimSpace(mounts.String()), "\n") {
			_, _, _, mnt, ok := mountLine(line)
			if !ok {
				continue
			}
			var l bytes.Buffer
			_ = b.ssh("vagrant", nil, &l, "sudo find "+shellQuote(mnt)+` -xdev -printf '%y\t%s\t%TY-%Tm-%TdT%TH:%TM\t%P\n' | sort -t "$(printf '\t')" -k4`)
			fmt.Fprintf(&listing, "# partition %d: %s\n%s", n+1, line, l.String())
			if len(keep) == 0 {
				continue
			}
			// Each filesystem's files go in a directory of their own, so two
			// partitions' files of the same name do not overwrite each other.
			if err := b.untarFrom(filepath.Join(dir, "files", fmt.Sprintf("p%d", n+1)), keepScript(mnt, keep)); err != nil {
				fmt.Fprintf(b.log, "pt: medium %s: keep: %v\n", m.ID, err)
			}
		}
		os.WriteFile(filepath.Join(dir, "files.tsv"), []byte(listing.String()), 0o644)
	}
}

// keepScript tars the files named in keep, under 5 MB, from mnt. All of it
// runs as root: a drive whose root the adopter left at mode 700 is still read.
func keepScript(mnt string, keep []string) string {
	names := make([]string, len(keep))
	for i, k := range keep {
		names[i] = "-name " + shellQuote(k)
	}
	inner := "cd " + shellQuote(mnt) + " && find . -xdev -type f \\( " + strings.Join(names, " -o ") +
		" \\) -size -5M -print0 | tar --null -T - -cf -"
	return "sudo sh -c " + shellQuote(inner)
}

// untarFrom runs script on the box as vagrant and extracts its tar stream
// into dir.
func (b *box) untarFrom(dir, script string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	untar := exec.Command("tar", "-C", dir, "-xf", "-", "--no-same-owner")
	pw, err := untar.StdinPipe()
	if err != nil {
		return err
	}
	untar.Stdout, untar.Stderr = b.log, b.log
	if err := untar.Start(); err != nil {
		return err
	}
	sshErr := b.ssh("vagrant", nil, pw, script)
	pw.Close()
	return errors.Join(sshErr, untar.Wait())
}
