package tui

import (
	"fmt"
	"os/exec"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ncnlvp/offbox/internal/core"
)

type tuiData struct {
	vms         []core.VMInfo
	metas       map[string]core.Meta
	volumes     []core.NamedVolume
	bases       []core.BaseImageInfo
	checks      []core.CheckItem
	snapshots   map[string][]core.SnapshotInfo
	currentBase string
	baseSummary string
	err         string
}

type refreshMsg struct {
	data tuiData
}

type actionDoneMsg struct {
	message string
	err     error
}

type execDoneMsg struct {
	label string
	err   error
}

type pendingAction struct {
	kind string
	name string
	arg  string
}

func loadData() tea.Msg {
	d := tuiData{metas: map[string]core.Meta{}, snapshots: map[string][]core.SnapshotInfo{}}
	d.vms = core.ListVMInfos()
	for _, m := range core.ListMeta() {
		d.metas[m.Name] = m
		if snaps, err := core.ListSnapshots(m.Name); err == nil {
			d.snapshots[m.Name] = snaps
		}
	}
	d.volumes = core.ListNamedVolumes()
	d.bases = core.ListBaseImages()
	d.checks = core.CheckHost()
	d.currentBase, _ = core.CurrentBaseImageName()
	d.baseSummary = core.BaseSummary()
	return refreshMsg{data: d}
}

func actionDone(message string, err error) actionDoneMsg {
	return actionDoneMsg{message: message, err: err}
}

func runPendingAction(pa pendingAction) tea.Cmd {
	return func() tea.Msg {
		switch pa.kind {
		case "reset":
			meta, err := core.LoadMeta(pa.name)
			if err != nil {
				return actionDone("", err)
			}
			newMeta, err := core.ResetVM(meta)
			if err != nil {
				return actionDone("", err)
			}
			res, err := core.StartVM(newMeta)
			if err != nil {
				return actionDone("", fmt.Errorf("reset finished but start failed: %w", err))
			}
			return actionDone(fmt.Sprintf("VM %s reset and started (%s)", newMeta.Name, res.IP), nil)
		case "destroy":
			meta, err := core.LoadMeta(pa.name)
			if err != nil {
				return actionDone("", err)
			}
			if err := core.DestroyVM(meta); err != nil {
				return actionDone("", err)
			}
			return actionDone(fmt.Sprintf("VM %s destroyed", pa.name), nil)
		case "delete-volume":
			if _, err := core.RemoveNamedVolume(pa.name, false); err != nil {
				return actionDone("", err)
			}
			return actionDone(fmt.Sprintf("named volume %s deleted", pa.name), nil)
		case "gc":
			res, err := core.GC()
			if err != nil {
				return actionDone("", err)
			}
			return actionDone(fmt.Sprintf("GC removed %d base image(s), %d temp file(s), build leftovers=%v; reclaimed %s",
				len(res.RemovedBases), len(res.RemovedTemps), res.RemovedBuild, humanBytes(res.ReclaimedBytes)), nil)
		}
		return actionDone("", fmt.Errorf("unknown action %q", pa.kind))
	}
}

func startVMCommand(name string) tea.Cmd {
	return func() tea.Msg {
		meta, err := core.LoadMeta(name)
		if err != nil {
			return actionDone("", err)
		}
		res, err := core.StartVM(meta)
		if err != nil {
			return actionDone("", err)
		}
		return actionDone(fmt.Sprintf("VM %s started at %s (%.1fs)", name, res.IP, res.Duration.Seconds()), nil)
	}
}

func stopVMCommand(name string) tea.Cmd {
	return func() tea.Msg {
		meta, err := core.LoadMeta(name)
		if err != nil {
			return actionDone("", err)
		}
		forced, err := core.StopVM(meta, false, 25*time.Second)
		if err != nil {
			return actionDone("", err)
		}
		if forced {
			return actionDone(fmt.Sprintf("VM %s stopped (forced)", name), nil)
		}
		return actionDone(fmt.Sprintf("VM %s stopped", name), nil)
	}
}

func createVMCommand(opts core.CreateOpts) tea.Cmd {
	return func() tea.Msg {
		meta, err := core.BuildMeta(opts)
		if err != nil {
			return createFormErrorMsg{err: err}
		}
		if err := core.CreateVM(meta); err != nil {
			return actionDone("", err)
		}
		res, err := core.StartVM(meta)
		if err != nil {
			return actionDone("", fmt.Errorf("VM created but start failed: %w", err))
		}
		return actionDone(fmt.Sprintf("VM %s (%s) created and started at %s", meta.Name, map[bool]string{true: "GUI", false: "CLI"}[meta.GUI], res.IP), nil)
	}
}

type createFormErrorMsg struct {
	err error
}

func createVolumeCommand(name string) tea.Cmd {
	return func() tea.Msg {
		v, err := core.CreateNamedVolume(name)
		if err != nil {
			return actionDone("", err)
		}
		return actionDone(fmt.Sprintf("named volume %s created", v.Name), nil)
	}
}

func attachVolumeCommand(vmName, spec string) tea.Cmd {
	return func() tea.Msg {
		meta, err := core.AttachVolume(vmName, spec)
		if err != nil {
			return actionDone("", err)
		}
		v := meta.Volumes[len(meta.Volumes)-1]
		return actionDone(fmt.Sprintf("volume %s -> %s (%s) attached to %s", v.Source, v.Target, roLabel(v.ReadOnly), meta.Name), nil)
	}
}

func detachVolumeCommand(vmName, target string) tea.Cmd {
	return func() tea.Msg {
		meta, err := core.DetachVolume(vmName, target)
		if err != nil {
			return actionDone("", err)
		}
		return actionDone(fmt.Sprintf("volume at %s detached from %s", target, meta.Name), nil)
	}
}

func cloneVMCommand(src, dst string) tea.Cmd {
	return func() tea.Msg {
		meta, err := core.CloneVM(core.CloneOpts{Source: src, Dest: dst, Fresh: false})
		if err != nil {
			return actionDone("", err)
		}
		return actionDone(fmt.Sprintf("VM %s cloned to %s (new MAC/UUID)", src, meta.Name), nil)
	}
}

func sshExec(meta core.Meta, ip string, label string) tea.Cmd {
	cmd, err := core.SSHCommand(meta, ip, nil, false)
	if err != nil {
		return func() tea.Msg { return actionDone("", err) }
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execDoneMsg{label: label, err: err}
	})
}

func consoleExec(name string) tea.Cmd {
	cmd := exec.Command("virsh", "-c", core.LibvirtURI(), "console", name)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execDoneMsg{label: "console " + name, err: err}
	})
}

func createSnapshotCommand(vmName, tag string) tea.Cmd {
	return func() tea.Msg {
		if err := core.CreateSnapshot(vmName, tag); err != nil {
			return actionDone("", err)
		}
		return actionDone(fmt.Sprintf("snapshot %q created for %s", tag, vmName), nil)
	}
}

func restoreSnapshotCommand(vmName, tag string) tea.Cmd {
	return func() tea.Msg {
		if err := core.RestoreSnapshot(vmName, tag); err != nil {
			return actionDone("", err)
		}
		return actionDone(fmt.Sprintf("snapshot %q restored for %s", tag, vmName), nil)
	}
}

func deleteSnapshotCommand(vmName, tag string) tea.Cmd {
	return func() tea.Msg {
		if err := core.DeleteSnapshot(vmName, tag); err != nil {
			return actionDone("", err)
		}
		return actionDone(fmt.Sprintf("snapshot %q deleted from %s", tag, vmName), nil)
	}
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func roLabel(ro bool) string {
	if ro {
		return "ro"
	}
	return "rw"
}
