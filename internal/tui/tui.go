// Package tui implements the interactive Bubble Tea interface for offbox.
package tui

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ncnlvp/offbox/internal/core"
)

type tabID int

const (
	tabVMs tabID = iota
	tabVolumes
	tabImages
	tabHost
)

type screenMode int

const (
	modeList screenMode = iota
	modePrompt
	modeForm
	modeNetForm
	modeConfirm
	modeBusy
	modeHelp
)

type promptState struct {
	title  string
	hint   string
	value  string
	busy   string
	submit func(string) tea.Cmd
}

type confirmState struct {
	title  string
	detail string
	action pendingAction
}

const (
	fieldName = iota
	fieldKind
	fieldKeymap
	fieldNet
	fieldDomains
	fieldIPs
	fieldCPUs
	fieldMem
	fieldDisk
	fieldVolumes
	fieldPassword
	fieldCount
)

type createForm struct {
	name     string
	kind     string // CLI or GUI
	keymap   string // console/X11 keyboard layout
	net      string // allow, restricted, none
	domains  string
	ips      string
	cpus     string
	mem      string
	disk     string
	volumes  string
	password string
	focus    int
	err      string
}

func newCreateForm(gui bool) createForm {
	kind := "CLI"
	if gui {
		kind = "GUI"
	}
	return createForm{
		kind:   kind,
		keymap: core.DefaultKeymap,
		net:    "allow",
		cpus:   strconv.Itoa(core.DefaultVCPUs),
		mem:    strconv.Itoa(core.DefaultMemoryMiB),
		disk:   strconv.Itoa(core.DefaultDiskGiB),
		focus:  fieldName,
	}
}

func (f *createForm) activeFields() []int {
	out := []int{fieldName, fieldKind, fieldKeymap, fieldNet}
	if f.net == "restricted" {
		out = append(out, fieldDomains, fieldIPs)
	}
	return append(out, fieldCPUs, fieldMem, fieldDisk, fieldVolumes, fieldPassword)
}

func (f *createForm) isActive(field int) bool {
	for _, x := range f.activeFields() {
		if x == field {
			return true
		}
	}
	return false
}

func (f *createForm) moveFocus(dir int) {
	active := f.activeFields()
	idx := 0
	for i, x := range active {
		if x == f.focus {
			idx = i
			break
		}
	}
	idx = (idx + dir + len(active)) % len(active)
	f.focus = active[idx]
}

func (f *createForm) textValuePtr(field int) *string {
	switch field {
	case fieldName:
		return &f.name
	case fieldKeymap:
		return &f.keymap
	case fieldDomains:
		return &f.domains
	case fieldIPs:
		return &f.ips
	case fieldCPUs:
		return &f.cpus
	case fieldMem:
		return &f.mem
	case fieldDisk:
		return &f.disk
	case fieldVolumes:
		return &f.volumes
	case fieldPassword:
		return &f.password
	}
	return nil
}

func cycleValue(values []string, cur string, dir int) string {
	idx := 0
	for i, v := range values {
		if v == cur {
			idx = i
			break
		}
	}
	idx = (idx + dir + len(values)) % len(values)
	return values[idx]
}

func (f *createForm) cycle(field int, dir int) {
	switch field {
	case fieldKind:
		f.kind = cycleValue([]string{"CLI", "GUI"}, f.kind, dir)
	case fieldNet:
		f.net = cycleValue([]string{"allow", "restricted", "none"}, f.net, dir)
	case fieldCPUs, fieldMem, fieldDisk:
		steps := map[int]struct {
			delta int
			min   int
		}{
			fieldCPUs: {1, 1},
			fieldMem:  {512, 1024},
			fieldDisk: {1, 20},
		}
		s := steps[field]
		v, err := strconv.Atoi(strings.TrimSpace(*f.textValuePtr(field)))
		if err != nil {
			v = s.min
		}
		v += dir * s.delta
		if v < s.min {
			v = s.min
		}
		*f.textValuePtr(field) = strconv.Itoa(v)
	}
}

func (f *createForm) appendRunes(s string) {
	if f.focus == fieldKind || f.focus == fieldNet || f.isActive(f.focus) == false {
		return
	}
	ptr := f.textValuePtr(f.focus)
	if ptr == nil {
		return
	}
	if f.focus == fieldCPUs || f.focus == fieldMem || f.focus == fieldDisk {
		for _, r := range s {
			if r >= '0' && r <= '9' {
				*ptr += string(r)
			}
		}
		return
	}
	*ptr += s
}

func (f *createForm) backspace() {
	if f.focus == fieldKind || f.focus == fieldNet {
		return
	}
	ptr := f.textValuePtr(f.focus)
	if ptr == nil {
		return
	}
	r := []rune(*ptr)
	if len(r) > 0 {
		*ptr = string(r[:len(r)-1])
	}
}

func splitListField(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == ';'
	})
}

func (f *createForm) buildOpts() (core.CreateOpts, error) {
	name := strings.TrimSpace(f.name)
	if err := core.ValidateName(name); err != nil {
		return core.CreateOpts{}, err
	}
	parseDefault := func(s string, def int, label string) (int, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return def, nil
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("%s must be a number", label)
		}
		return n, nil
	}
	cpus, err := parseDefault(f.cpus, core.DefaultVCPUs, "vCPUs")
	if err != nil {
		return core.CreateOpts{}, err
	}
	mem, err := parseDefault(f.mem, core.DefaultMemoryMiB, "memory")
	if err != nil {
		return core.CreateOpts{}, err
	}
	disk, err := parseDefault(f.disk, core.DefaultDiskGiB, "disk size")
	if err != nil {
		return core.CreateOpts{}, err
	}
	keymap, err := core.NormalizeKeymap(f.keymap)
	if err != nil {
		return core.CreateOpts{}, err
	}
	var domains, ips []string
	if f.net == "restricted" {
		domains = splitListField(f.domains)
		ips = splitListField(f.ips)
	}
	opts := core.CreateOpts{
		Name:            name,
		GUI:             f.kind == "GUI",
		Net:             f.net,
		Domains:         domains,
		IPs:             ips,
		CPUs:            cpus,
		MemoryMiB:       mem,
		DiskGiB:         disk,
		User:            core.DefaultUser,
		Volumes:         strings.Fields(f.volumes),
		ConsolePassword: f.password,
		Keymap:          keymap,
	}
	if opts.GUI {
		opts.ForceCLI = false
	}
	return opts, nil
}

const (
	netFieldMode = iota
	netFieldDomains
	netFieldIPs
)

type netFormState struct {
	vmName  string
	mode    string // allow, restricted, none
	domains string
	ips     string
	focus   int
	err     string
}

func newNetFormState(meta core.Meta) netFormState {
	mode := meta.Net.Mode
	if mode == "" {
		mode = "allow"
	}
	return netFormState{
		vmName:  meta.Name,
		mode:    mode,
		domains: strings.Join(meta.Net.Domains, ", "),
		ips:     strings.Join(meta.Net.IPs, ", "),
		focus:   netFieldMode,
	}
}

func (f *netFormState) activeFields() []int {
	if f.mode == "restricted" {
		return []int{netFieldMode, netFieldDomains, netFieldIPs}
	}
	return []int{netFieldMode}
}

func (f *netFormState) isActive(field int) bool {
	for _, x := range f.activeFields() {
		if x == field {
			return true
		}
	}
	return false
}

func (f *netFormState) moveFocus(dir int) {
	active := f.activeFields()
	idx := 0
	for i, x := range active {
		if x == f.focus {
			idx = i
			break
		}
	}
	idx = (idx + dir + len(active)) % len(active)
	f.focus = active[idx]
}

func (f *netFormState) cycleMode(dir int) {
	f.mode = cycleValue([]string{"allow", "restricted", "none"}, f.mode, dir)
	if !f.isActive(f.focus) {
		f.focus = netFieldMode
	}
}

func (f *netFormState) textValuePtr(field int) *string {
	switch field {
	case netFieldDomains:
		return &f.domains
	case netFieldIPs:
		return &f.ips
	}
	return nil
}

func (f *netFormState) appendRunes(s string) {
	if f.focus == netFieldMode || !f.isActive(f.focus) {
		return
	}
	if ptr := f.textValuePtr(f.focus); ptr != nil {
		*ptr += s
	}
}

func (f *netFormState) backspace() {
	if f.focus == netFieldMode {
		return
	}
	ptr := f.textValuePtr(f.focus)
	if ptr == nil {
		return
	}
	r := []rune(*ptr)
	if len(r) > 0 {
		*ptr = string(r[:len(r)-1])
	}
}

func (f *netFormState) build() (string, []string, []string, error) {
	mode, err := core.NormalizeNetMode(f.mode)
	if err != nil {
		return "", nil, nil, err
	}
	if mode != "restricted" {
		return mode, nil, nil, nil
	}
	domains, err := core.ValidateDomains(splitListField(f.domains))
	if err != nil {
		return "", nil, nil, err
	}
	ips, err := core.ValidateIPs(splitListField(f.ips))
	if err != nil {
		return "", nil, nil, err
	}
	return mode, domains, ips, nil
}

type model struct {
	width  int
	height int
	tab    tabID
	mode   screenMode
	data   tuiData

	now        time.Time
	cpuHistory []float64

	vmCursor   int
	volCursor  int
	baseCursor int

	status    string
	statusErr bool
	busyText  string

	prompt  promptState
	form    createForm
	netForm netFormState
	confirm confirmState
}

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m *model) setStatus(msg string, isErr bool) {
	m.status = msg
	m.statusErr = isErr
}

func (m *model) clampCursors() {
	if len(m.data.vms) == 0 {
		m.vmCursor = 0
	} else {
		if m.vmCursor >= len(m.data.vms) {
			m.vmCursor = len(m.data.vms) - 1
		}
		if m.vmCursor < 0 {
			m.vmCursor = 0
		}
	}
	if len(m.data.volumes) == 0 {
		m.volCursor = 0
	} else {
		if m.volCursor >= len(m.data.volumes) {
			m.volCursor = len(m.data.volumes) - 1
		}
		if m.volCursor < 0 {
			m.volCursor = 0
		}
	}
	if len(m.data.bases) == 0 {
		m.baseCursor = 0
	} else {
		if m.baseCursor >= len(m.data.bases) {
			m.baseCursor = len(m.data.bases) - 1
		}
		if m.baseCursor < 0 {
			m.baseCursor = 0
		}
	}
}

func (m model) selectedVM() *core.VMInfo {
	if len(m.data.vms) == 0 || m.vmCursor < 0 || m.vmCursor >= len(m.data.vms) {
		return nil
	}
	return &m.data.vms[m.vmCursor]
}

func (m model) selectedVolume() *core.NamedVolume {
	if len(m.data.volumes) == 0 || m.volCursor < 0 || m.volCursor >= len(m.data.volumes) {
		return nil
	}
	return &m.data.volumes[m.volCursor]
}

func (m model) selectedBase() *core.BaseImageInfo {
	if len(m.data.bases) == 0 || m.baseCursor < 0 || m.baseCursor >= len(m.data.bases) {
		return nil
	}
	return &m.data.bases[m.baseCursor]
}

func (m model) selectedMeta() (core.Meta, bool) {
	sel := m.selectedVM()
	if sel == nil {
		return core.Meta{}, false
	}
	meta, ok := m.data.metas[sel.Name]
	return meta, ok
}

func (m model) Init() tea.Cmd {
	return tea.Batch(loadData, tickCmd())
}

func keyText(msg tea.KeyMsg, key string) string {
	if len(msg.Runes) > 0 {
		var b strings.Builder
		for _, r := range msg.Runes {
			if r >= 32 && r != 127 {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	if key == " " || msg.Type == tea.KeySpace {
		return " "
	}
	return ""
}

func (m model) openPrompt(title, hint, busy, initial string, submit func(string) tea.Cmd) (tea.Model, tea.Cmd) {
	m.mode = modePrompt
	m.prompt = promptState{title: title, hint: hint, value: initial, busy: busy, submit: submit}
	m.setStatus("", false)
	return m, nil
}

func (m model) openConfirm(title, detail, busyText string, action pendingAction) (tea.Model, tea.Cmd) {
	m.mode = modeConfirm
	m.confirm = confirmState{title: title, detail: detail, action: action}
	m.busyText = busyText
	m.setStatus("", false)
	return m, nil
}

func (m model) startVM(name string) (tea.Model, tea.Cmd) {
	sel := m.selectedVM()
	if sel != nil && sel.Name == name && sel.State == "running" {
		m.setStatus(fmt.Sprintf("%s is already running", name), false)
		return m, nil
	}
	m.mode = modeBusy
	m.busyText = fmt.Sprintf("Starting %s...", name)
	return m, startVMCommand(name)
}

func (m model) sshToSelected() (tea.Model, tea.Cmd) {
	sel := m.selectedVM()
	if sel == nil {
		return m, nil
	}
	if sel.State != "running" {
		return m.startVM(sel.Name)
	}
	meta, ok := m.selectedMeta()
	if !ok {
		m.setStatus("VM metadata missing; press r to refresh", true)
		return m, nil
	}
	ip := sel.IP
	if ip == "" {
		ip = core.GetVMIP(sel.Name)
	}
	if ip == "" {
		m.setStatus("VM IP not found yet; press r to refresh", true)
		return m, nil
	}
	m.mode = modeBusy
	m.busyText = fmt.Sprintf("SSH to %s (%s)...", sel.Name, ip)
	return m, sshExec(meta, ip, "ssh "+sel.Name)
}

func (m model) openGUI(meta core.Meta) (tea.Model, tea.Cmd) {
	uri, err := core.SpiceURI(meta)
	if err != nil {
		m.setStatus(err.Error(), true)
		return m, nil
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		m.setStatus("SPICE URI: "+uri+" (no graphical display in this session)", false)
		return m, nil
	}
	for _, bin := range []string{"spicy", "remote-viewer", "virt-viewer"} {
		if path, ok := core.LookPath(bin); ok {
			m.setStatus("", false)
			return m, openGUICommand(meta, path, bin, uri)
		}
	}
	m.setStatus("SPICE URI: "+uri+" (install spicy or virt-viewer to open it)", false)
	return m, nil
}

func (m model) handleVMKeys(key string, msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	sel := m.selectedVM()
	switch key {
	case "up", "k":
		if m.vmCursor > 0 {
			m.vmCursor--
		}
		return m, nil
	case "down", "j":
		if m.vmCursor < len(m.data.vms)-1 {
			m.vmCursor++
		}
		return m, nil
	case "n":
		m.mode = modeForm
		m.form = newCreateForm(false)
		m.setStatus("", false)
		return m, nil
	case "g":
		m.mode = modeForm
		m.form = newCreateForm(true)
		m.setStatus("", false)
		return m, nil
	case "m":
		if sel == nil {
			return m, nil
		}
		meta, ok := m.selectedMeta()
		if !ok {
			m.setStatus("VM metadata missing; press r to refresh", true)
			return m, nil
		}
		m.mode = modeNetForm
		m.netForm = newNetFormState(meta)
		m.setStatus("", false)
		return m, nil
	case "enter":
		return m.sshToSelected()
	case "u":
		if sel == nil {
			return m, nil
		}
		return m.startVM(sel.Name)
	case "s":
		if sel == nil {
			return m, nil
		}
		if sel.State != "running" {
			m.setStatus(fmt.Sprintf("%s is not running", sel.Name), false)
			return m, nil
		}
		m.mode = modeBusy
		m.busyText = fmt.Sprintf("Stopping %s...", sel.Name)
		return m, stopVMCommand(sel.Name)
	case "R":
		if sel == nil {
			return m, nil
		}
		detail := "The current disk overlay will be discarded and recreated from the golden image. Shared and named volumes are preserved."
		return m.openConfirm(
			fmt.Sprintf("Reset VM %s?", sel.Name),
			detail,
			fmt.Sprintf("Resetting %s...", sel.Name),
			pendingAction{kind: "reset", name: sel.Name},
		)
	case "d":
		if sel == nil {
			return m, nil
		}
		detail := "The VM, its disk, cloud-init seed and network policy will be deleted permanently. Shared and named volumes are preserved."
		return m.openConfirm(
			fmt.Sprintf("Destroy VM %s?", sel.Name),
			detail,
			fmt.Sprintf("Destroying %s...", sel.Name),
			pendingAction{kind: "destroy", name: sel.Name},
		)
	case "x":
		if sel == nil {
			return m, nil
		}
		if core.DomainState(sel.Name) == "absent" {
			m.setStatus("libvirt domain missing for "+sel.Name, true)
			return m, nil
		}
		m.mode = modeBusy
		m.busyText = fmt.Sprintf("Opening serial console for %s (exit with Ctrl+])...", sel.Name)
		return m, consoleExec(sel.Name)
	case "G":
		if sel == nil {
			return m, nil
		}
		meta, ok := m.selectedMeta()
		if !ok || !meta.GUI {
			m.setStatus("selected VM is not a GUI VM", true)
			return m, nil
		}
		return m.openGUI(meta)
	case "c":
		if sel == nil {
			return m, nil
		}
		return m.openPrompt(
			fmt.Sprintf("Clone VM %s", sel.Name),
			"Destination name (source disk is copied; source must be stopped)",
			fmt.Sprintf("Cloning %s...", sel.Name),
			sel.Name+"-clone",
			func(value string) tea.Cmd { return cloneVMCommand(sel.Name, strings.TrimSpace(value)) },
		)
	case "v":
		if sel == nil {
			return m, nil
		}
		return m.openPrompt(
			fmt.Sprintf("Attach volume to %s", sel.Name),
			"HOST:GUEST[:ro|rw] e.g. loot:/loot or ./data:/data:ro (VM must be stopped)",
			fmt.Sprintf("Attaching volume to %s...", sel.Name),
			"",
			func(value string) tea.Cmd { return attachVolumeCommand(sel.Name, strings.TrimSpace(value)) },
		)
	case "V":
		if sel == nil {
			return m, nil
		}
		meta, ok := m.selectedMeta()
		if !ok || len(meta.Volumes) == 0 {
			m.setStatus("selected VM has no volumes", false)
			return m, nil
		}
		var targets []string
		for _, v := range meta.Volumes {
			targets = append(targets, v.Target)
		}
		return m.openPrompt(
			fmt.Sprintf("Detach volume from %s", sel.Name),
			"Guest target to detach: "+strings.Join(targets, ", "),
			fmt.Sprintf("Detaching volume from %s...", sel.Name),
			"",
			func(value string) tea.Cmd { return detachVolumeCommand(sel.Name, strings.TrimSpace(value)) },
		)
	case "S":
		if sel == nil {
			return m, nil
		}
		return m.openPrompt(
			fmt.Sprintf("Create snapshot for %s", sel.Name),
			"Snapshot tag (VM must be stopped)",
			fmt.Sprintf("Creating snapshot for %s...", sel.Name),
			"",
			func(value string) tea.Cmd { return createSnapshotCommand(sel.Name, strings.TrimSpace(value)) },
		)
	case "T":
		if sel == nil {
			return m, nil
		}
		snaps := m.data.snapshots[sel.Name]
		hint := "Snapshot tag to restore (VM must be stopped)"
		if len(snaps) > 0 {
			var names []string
			for _, s := range snaps {
				names = append(names, s.Name)
			}
			hint = "Tag to restore: " + strings.Join(names, ", ")
		}
		return m.openPrompt(
			fmt.Sprintf("Restore snapshot for %s", sel.Name),
			hint,
			fmt.Sprintf("Restoring snapshot for %s...", sel.Name),
			"",
			func(value string) tea.Cmd { return restoreSnapshotCommand(sel.Name, strings.TrimSpace(value)) },
		)
	case "D":
		if sel == nil {
			return m, nil
		}
		return m.openPrompt(
			fmt.Sprintf("Delete snapshot from %s", sel.Name),
			"Snapshot tag to delete (VM must be stopped)",
			fmt.Sprintf("Deleting snapshot from %s...", sel.Name),
			"",
			func(value string) tea.Cmd { return deleteSnapshotCommand(sel.Name, strings.TrimSpace(value)) },
		)
	}
	_ = msg
	return m, nil
}

func (m model) handleVolumeKeys(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.volCursor > 0 {
			m.volCursor--
		}
		return m, nil
	case "down", "j":
		if m.volCursor < len(m.data.volumes)-1 {
			m.volCursor++
		}
		return m, nil
	case "n":
		return m.openPrompt(
			"Create named volume",
			"Volume name (letters/digits/._- only)",
			"Creating named volume...",
			"",
			func(value string) tea.Cmd { return createVolumeCommand(strings.TrimSpace(value)) },
		)
	case "d":
		sel := m.selectedVolume()
		if sel == nil {
			return m, nil
		}
		detail := "Directory " + sel.Path + " will be deleted permanently."
		if len(sel.UsedBy) > 0 {
			detail += " It is referenced by: " + strings.Join(sel.UsedBy, ", ") + " (in use, deletion will be refused unless detached first)."
		}
		return m.openConfirm(
			fmt.Sprintf("Delete named volume %s?", sel.Name),
			detail,
			fmt.Sprintf("Deleting named volume %s...", sel.Name),
			pendingAction{kind: "delete-volume", name: sel.Name},
		)
	}
	return m, nil
}

func (m model) handleImageKeys(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.baseCursor > 0 {
			m.baseCursor--
		}
		return m, nil
	case "down", "j":
		if m.baseCursor < len(m.data.bases)-1 {
			m.baseCursor++
		}
		return m, nil
	case "g":
		bases, temps, buildExists, bytes, err := core.PlanGC()
		if err != nil {
			m.setStatus(err.Error(), true)
			return m, nil
		}
		if len(bases) == 0 && len(temps) == 0 && !buildExists {
			m.setStatus("nothing to clean (no unreferenced base images or builder leftovers)", false)
			return m, nil
		}
		detail := fmt.Sprintf("%d unreferenced base image(s), %d temp file(s), builder leftovers=%v. Reclaimable: %s.",
			len(bases), len(temps), buildExists, humanBytes(bytes))
		if len(bases) > 0 {
			detail += " Keep in mind running VMs are never affected because referenced bases are retained."
		}
		return m.openConfirm(
			"Run garbage collection?",
			detail,
			"Cleaning unreferenced images...",
			pendingAction{kind: "gc"},
		)
	}
	return m, nil
}

func (m model) handleListKeys(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q":
		return m, tea.Quit
	case "?":
		m.mode = modeHelp
		return m, nil
	case "r":
		m.setStatus("refreshing...", false)
		return m, loadData
	case "tab":
		m.tab = (m.tab + 1) % 4
		m.setStatus("", false)
		return m, nil
	case "shift+tab":
		m.tab = (m.tab + 3) % 4
		m.setStatus("", false)
		return m, nil
	case "1":
		m.tab = tabVMs
		return m, nil
	case "2":
		m.tab = tabVolumes
		return m, nil
	case "3":
		m.tab = tabImages
		return m, nil
	case "4":
		m.tab = tabHost
		return m, nil
	}
	switch m.tab {
	case tabVMs:
		return m.handleVMKeys(key, tea.KeyMsg{})
	case tabVolumes:
		return m.handleVolumeKeys(key)
	case tabImages:
		return m.handleImageKeys(key)
	case tabHost:
		return m, nil
	}
	return m, nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		m.now = time.Time(msg)
		host, sample := collectHostTelemetry(m.data.cpu)
		m.data.host = host
		m.data.cpu = sample
		m.cpuHistory = append(m.cpuHistory, host.CPU)
		if len(m.cpuHistory) > 180 {
			m.cpuHistory = m.cpuHistory[len(m.cpuHistory)-180:]
		}
		return m, tickCmd()

	case refreshMsg:
		m.data = msg.data
		m.clampCursors()
		if m.now.IsZero() {
			m.now = time.Now()
		}
		if len(m.cpuHistory) == 0 {
			// Seed the graph with the current level so it is immediately
			// readable instead of starting as an empty strip.
			for i := 0; i < 64; i++ {
				m.cpuHistory = append(m.cpuHistory, m.data.host.CPU)
			}
		}
		return m, nil

	case actionDoneMsg:
		m.mode = modeList
		m.busyText = ""
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
		} else {
			m.setStatus(msg.message, false)
		}
		return m, loadData

	case createFormErrorMsg:
		m.mode = modeForm
		m.busyText = ""
		m.form.err = msg.err.Error()
		return m, nil

	case execDoneMsg:
		m.mode = modeList
		m.busyText = ""
		if msg.err != nil {
			m.setStatus(fmt.Sprintf("%s ended: %v", msg.label, msg.err), true)
		} else {
			m.setStatus(msg.label+" ended", false)
		}
		return m, loadData

	case tea.KeyMsg:
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeBusy:
			return m, nil

		case modeHelp:
			m.mode = modeList
			return m, nil

		case modeConfirm:
			switch strings.ToLower(key) {
			case "y":
				action := m.confirm.action
				m.mode = modeBusy
				return m, runPendingAction(action)
			case "n", "esc", "q", "enter":
				m.mode = modeList
				m.setStatus("cancelled", false)
				return m, nil
			}
			return m, nil

		case modePrompt:
			switch key {
			case "esc":
				m.mode = modeList
				m.setStatus("cancelled", false)
				return m, nil
			case "enter":
				value := strings.TrimSpace(m.prompt.value)
				submit := m.prompt.submit
				busy := m.prompt.busy
				m.prompt = promptState{}
				m.mode = modeBusy
				m.busyText = busy
				if submit == nil {
					m.mode = modeList
					return m, nil
				}
				return m, submit(value)
			case "backspace", "ctrl+h":
				r := []rune(m.prompt.value)
				if len(r) > 0 {
					m.prompt.value = string(r[:len(r)-1])
				}
				return m, nil
			case "ctrl+u":
				m.prompt.value = ""
				return m, nil
			default:
				if txt := keyText(msg, key); txt != "" {
					m.prompt.value += txt
				}
				return m, nil
			}

		case modeForm:
			f := &m.form
			submit := func() (tea.Model, tea.Cmd) {
				opts, err := f.buildOpts()
				if err != nil {
					f.err = err.Error()
					return m, nil
				}
				f.err = ""
				m.mode = modeBusy
				m.busyText = fmt.Sprintf("Creating VM %s...", opts.Name)
				return m, createVMCommand(opts)
			}
			switch key {
			case "esc":
				m.mode = modeList
				m.form = createForm{}
				m.setStatus("cancelled", false)
				return m, nil
			case "ctrl+s":
				return submit()
			case "enter":
				active := f.activeFields()
				if len(active) > 0 && f.focus == active[len(active)-1] {
					return submit()
				}
				f.err = ""
				f.moveFocus(1)
				return m, nil
			case "tab", "down":
				f.err = ""
				f.moveFocus(1)
				return m, nil
			case "shift+tab", "up":
				f.err = ""
				f.moveFocus(-1)
				return m, nil
			case "left":
				f.err = ""
				f.cycle(f.focus, -1)
				return m, nil
			case "right":
				f.err = ""
				f.cycle(f.focus, 1)
				return m, nil
			case " ":
				f.err = ""
				if f.focus == fieldKind || f.focus == fieldNet {
					f.cycle(f.focus, 1)
				} else {
					f.appendRunes(" ")
				}
				return m, nil
			case "backspace", "ctrl+h":
				f.err = ""
				f.backspace()
				return m, nil
			case "ctrl+u":
				f.err = ""
				if ptr := f.textValuePtr(f.focus); ptr != nil {
					*ptr = ""
				}
				return m, nil
			default:
				if txt := keyText(msg, key); txt != "" {
					f.err = ""
					f.appendRunes(txt)
				}
				return m, nil
			}

		case modeNetForm:
			f := &m.netForm
			submit := func() (tea.Model, tea.Cmd) {
				mode, domains, ips, err := f.build()
				if err != nil {
					f.err = err.Error()
					return m, nil
				}
				f.err = ""
				m.mode = modeBusy
				m.busyText = fmt.Sprintf("Updating network for %s...", f.vmName)
				return m, setNetCommand(f.vmName, mode, domains, ips)
			}
			switch key {
			case "esc":
				m.mode = modeList
				m.netForm = netFormState{}
				m.setStatus("cancelled", false)
				return m, nil
			case "ctrl+s":
				return submit()
			case "enter":
				active := f.activeFields()
				if len(active) > 0 && f.focus == active[len(active)-1] {
					return submit()
				}
				f.err = ""
				f.moveFocus(1)
				return m, nil
			case "tab", "down":
				f.err = ""
				f.moveFocus(1)
				return m, nil
			case "shift+tab", "up":
				f.err = ""
				f.moveFocus(-1)
				return m, nil
			case "left":
				f.err = ""
				if f.focus == netFieldMode {
					f.cycleMode(-1)
				}
				return m, nil
			case "right":
				f.err = ""
				if f.focus == netFieldMode {
					f.cycleMode(1)
				}
				return m, nil
			case " ":
				f.err = ""
				if f.focus == netFieldMode {
					f.cycleMode(1)
				} else {
					f.appendRunes(" ")
				}
				return m, nil
			case "backspace", "ctrl+h":
				f.err = ""
				f.backspace()
				return m, nil
			case "ctrl+u":
				f.err = ""
				if ptr := f.textValuePtr(f.focus); ptr != nil {
					*ptr = ""
				}
				return m, nil
			default:
				if txt := keyText(msg, key); txt != "" {
					f.err = ""
					f.appendRunes(txt)
				}
				return m, nil
			}

		case modeList:
			return m.handleListKeys(key)
		}
	}
	return m, nil
}

// Run starts the interactive TUI.
func Run() error {
	m := model{width: 112, height: 36}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

var _ = time.Second
