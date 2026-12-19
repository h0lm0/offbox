package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

func yamlQuote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(b.String(), "\n")
}

type cloudFile struct {
	Path        string
	Permissions string
	Content     string
}

// RenderCloudInit generates NoCloud user-data and meta-data for a VM.
func RenderCloudInit(meta Meta) (string, string, error) {
	_, pubkey, err := ProjectKey()
	if err != nil {
		return "", "", err
	}
	keymap, err := NormalizeKeymap(meta.Keymap)
	if err != nil {
		return "", "", err
	}
	keys := []string{pubkey}
	for _, k := range meta.ExtraSSHKeys {
		found := false
		for _, existing := range keys {
			if existing == k {
				found = true
				break
			}
		}
		if !found {
			keys = append(keys, k)
		}
	}
	user := meta.User
	if user == "" {
		user = DefaultUser
	}

	files := []cloudFile{
		{
			Path:        "/etc/vconsole.conf",
			Permissions: "0644",
			Content:     "KEYMAP=" + keymap + "\n",
		},
		{
			Path:        "/etc/X11/xorg.conf.d/00-keyboard.conf",
			Permissions: "0644",
			Content: "Section \"InputClass\"\n" +
				"        Identifier \"offbox-keyboard\"\n" +
				"        MatchIsKeyboard \"on\"\n" +
				"        Option \"XkbModel\" \"pc105\"\n" +
				"        Option \"XkbLayout\" \"" + keymap + "\"\n" +
				"EndSection\n",
		},
	}
	if meta.GUI {
		files = append(files,
			cloudFile{
				Path:        "/etc/lightdm/lightdm.conf.d/50-offbox-autologin.conf",
				Permissions: "0644",
				Content: "[Seat:*]\n" +
					"autologin-user=" + user + "\n" +
					"autologin-user-timeout=0\n" +
					"autologin-session=xfce\n" +
					"allow-user-switching=false\n",
			},
			// The VM user has a locked password (SSH is key-only). A screensaver
			// lock screen or LightDM greeter after idle would therefore make the
			// desktop impossible to unlock, so keep the disposable XFCE session
			// unlocked and avoid the screensaver explicitly.
			cloudFile{
				Path:        "/etc/xdg/autostart/xfce4-screensaver.desktop",
				Permissions: "0644",
				Content: "[Desktop Entry]\n" +
					"Type=Application\n" +
					"Name=Xfce Screensaver\n" +
					"Exec=/bin/true\n" +
					"Hidden=true\n" +
					"NoDisplay=true\n",
			},
			cloudFile{
				Path:        "/etc/xdg/xfce4/xfconf/xfce-perchannel-xml/xfce4-screensaver.xml",
				Permissions: "0644",
				Content: "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
					"<channel name=\"xfce4-screensaver\" version=\"1.0\">\n" +
					"  <property name=\"saver\" type=\"empty\">\n" +
					"    <property name=\"enabled\" type=\"bool\" value=\"false\"/>\n" +
					"    <property name=\"idle-activation\" type=\"empty\">\n" +
					"      <property name=\"enabled\" type=\"bool\" value=\"false\"/>\n" +
					"    </property>\n" +
					"  </property>\n" +
					"  <property name=\"lock\" type=\"empty\">\n" +
					"    <property name=\"enabled\" type=\"bool\" value=\"false\"/>\n" +
					"    <property name=\"saver-activation\" type=\"empty\">\n" +
					"      <property name=\"enabled\" type=\"bool\" value=\"false\"/>\n" +
					"    </property>\n" +
					"    <property name=\"sleep-activation\" type=\"bool\" value=\"false\"/>\n" +
					"    <property name=\"logout\" type=\"empty\">\n" +
					"      <property name=\"enabled\" type=\"bool\" value=\"false\"/>\n" +
					"    </property>\n" +
					"    <property name=\"user-switching\" type=\"empty\">\n" +
					"      <property name=\"enabled\" type=\"bool\" value=\"false\"/>\n" +
					"    </property>\n" +
					"  </property>\n" +
					"</channel>\n",
			},
		)
	}
	volumes := VolumesForMeta(meta)
	if len(volumes) > 0 {
		files = append(files, cloudFile{
			Path:        "/etc/modules-load.d/offbox-virtiofs.conf",
			Permissions: "0644",
			Content:     "virtiofs\n",
		})
	}

	var lines []string
	lines = append(lines,
		"#cloud-config",
		"hostname: "+yamlQuote(meta.Name),
		"manage_etc_hosts: true",
		"preserve_hostname: false",
		"users:",
		"  - name: "+yamlQuote(user),
		"    gecos: offbox",
		"    groups: [wheel]",
		"    sudo: [\"ALL=(ALL) NOPASSWD:ALL\"]",
		"    shell: /bin/bash",
	)
	if meta.ConsolePassword != "" {
		lines = append(lines,
			"    lock_passwd: false",
			"    plain_text_passwd: "+yamlQuote(meta.ConsolePassword),
		)
	} else {
		lines = append(lines, "    lock_passwd: true")
	}
	lines = append(lines, "    ssh_authorized_keys:")
	for _, k := range keys {
		lines = append(lines, "      - "+yamlQuote(k))
	}
	lines = append(lines,
		"ssh_pwauth: false",
		"disable_root: true",
		"ssh_deletekeys: true",
		"ssh_genkeytypes: [ed25519, ecdsa]",
		"package_update: false",
		"package_upgrade: false",
	)
	if len(files) > 0 {
		lines = append(lines, "write_files:")
		for _, f := range files {
			lines = append(lines,
				"  - path: "+f.Path,
				"    owner: root:root",
				"    permissions: '"+f.Permissions+"'",
				"    content: |",
			)
			for _, contentLine := range strings.Split(strings.TrimSuffix(f.Content, "\n"), "\n") {
				if contentLine == "" {
					lines = append(lines, "")
				} else {
					lines = append(lines, "      "+contentLine)
				}
			}
		}
	}

	runcmd := []string{
		"systemctl enable --now sshd",
		"systemctl enable --now qemu-guest-agent",
		"systemctl enable --now spice-vdagentd || true",
		"sh -c 'getent group docker >/dev/null 2>&1 && usermod -aG docker " + user + " || true'",
		"systemctl restart systemd-vconsole-setup || true",
	}
	if meta.GUI {
		runcmd = append(runcmd,
			"systemctl set-default graphical.target",
			"systemctl enable --now lightdm",
		)
	} else {
		runcmd = append(runcmd, "systemctl set-default multi-user.target")
	}
	for _, v := range volumes {
		runcmd = append(runcmd, VolumeMountCommand(v))
	}
	lines = append(lines, "runcmd:")
	for _, cmd := range runcmd {
		lines = append(lines, "  - "+yamlQuote(cmd))
	}

	userData := strings.Join(lines, "\n") + "\n"
	metaData := fmt.Sprintf("instance-id: %s-%s\nlocal-hostname: %s\n", meta.Name, meta.UUID, meta.Name)
	return userData, metaData, nil
}

// isoCommandWithVolid builds an ISO creation command using whichever tool is
// installed (genisoimage on Fedora/Debian, xorriso or mkisofs on Arch/others).
func isoCommandWithVolid(output, volid string, inputs ...string) ([]string, error) {
	base := []string{"-quiet", "-output", output, "-volid", volid, "-joliet", "-rock"}
	if p, ok := LookPath("genisoimage"); ok {
		return append(append([]string{p}, base...), inputs...), nil
	}
	if p, ok := LookPath("xorriso"); ok {
		args := append([]string{p, "-as", "mkisofs"}, base...)
		return append(args, inputs...), nil
	}
	if p, ok := LookPath("mkisofs"); ok {
		return append(append([]string{p}, base...), inputs...), nil
	}
	return nil, errors.New("no ISO generator found: install genisoimage, xorriso or mkisofs")
}

// isoCommand builds the cloud-init NoCloud ISO command.
func isoCommand(output string, inputs ...string) ([]string, error) {
	return isoCommandWithVolid(output, "cidata", inputs...)
}

func runISO(output string, inputs ...string) (CmdResult, error) {
	cmd, err := isoCommand(output, inputs...)
	if err != nil {
		return CmdResult{}, err
	}
	return RunCapture(cmd[0], cmd[1:]...)
}

// VolumeMountCommand returns the idempotent shell command that registers a
// virtiofs volume in /etc/fstab and mounts it in the guest.
func VolumeMountCommand(v Volume) string {
	opts := "defaults"
	fstabOpts := "defaults,nofail"
	if v.ReadOnly {
		opts = "ro"
		fstabOpts = "ro,nofail"
	}
	return fmt.Sprintf(
		"sh -c 'mkdir -p %s && (grep -qs \" %s \" /etc/fstab || echo \"%s %s virtiofs %s 0 0\" >> /etc/fstab) && (mountpoint -q %s || mount -t virtiofs -o %s %s %s)'",
		v.Target, v.Tag, v.Tag, v.Target, fstabOpts, v.Target, opts, v.Tag, v.Target,
	)
}

func volumeSyncScript(meta Meta) string {
	vols := VolumesForMeta(meta)
	if len(vols) == 0 {
		return ""
	}
	parts := make([]string, 0, len(vols))
	for _, v := range vols {
		// The post-boot sync runs over SSH as the unprivileged VM user; cloud-init
		// executes the same helper as root during first boot, so only this path
		// needs sudo to create the mountpoint and append /etc/fstab.
		parts = append(parts, "sudo "+VolumeMountCommand(v))
	}
	return strings.Join(parts, " && ")
}

// CreateSeedISO writes cloud-init files and builds the NoCloud ISO.
func CreateSeedISO(meta Meta) error {
	dir := vmDir(meta.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	userData, metaData, err := RenderCloudInit(meta)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dir+"/user-data", []byte(userData), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(dir+"/meta-data", []byte(metaData), 0o644); err != nil {
		return err
	}
	seed := vmSeed(meta.Name)
	_ = os.Remove(seed)
	cmd, err := isoCommand(seed, dir+"/meta-data", dir+"/user-data")
	if err != nil {
		return err
	}
	res, err := RunCapture(cmd[0], cmd[1:]...)
	if err != nil {
		return resultError("failed to create cloud-init ISO", res, err)
	}
	if _, err := os.Stat(seed); err != nil {
		return fmt.Errorf("failed to create cloud-init ISO")
	}
	return nil
}
