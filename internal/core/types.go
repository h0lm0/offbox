package core

import "time"

// NetConfig is the stored network policy of a VM.
type NetConfig struct {
	Mode    string   `json:"mode"`
	Domains []string `json:"domains"`
	IPs     []string `json:"ips"`
}

// Volume is a virtiofs shared folder attached to a VM.
type Volume struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readonly"`
	Tag      string `json:"tag"`
}

// Meta is the persistent metadata of one offbox VM.
type Meta struct {
	Name            string    `json:"name"`
	User            string    `json:"user"`
	GUI             bool      `json:"gui"`
	Net             NetConfig `json:"net"`
	CPUs            int       `json:"cpus"`
	MemoryMiB       int       `json:"memory_mib"`
	DiskGiB         int       `json:"disk_gib"`
	MAC             string    `json:"mac"`
	UUID            string    `json:"uuid"`
	ExtraSSHKeys    []string  `json:"extra_ssh_keys"`
	Volumes         []Volume  `json:"volumes,omitempty"`
	BaseImage       string    `json:"base_image,omitempty"`
	ConsolePassword string    `json:"console_password,omitempty"`
	Keymap          string    `json:"keymap,omitempty"`
	Artex           bool      `json:"artex,omitempty"`
	Created         string    `json:"created"`
}

// CreateOpts are the user options accepted by `new` / `create`.
type CreateOpts struct {
	Name            string
	GUI             bool
	ForceCLI        bool
	Net             string
	Domains         []string
	IPs             []string
	CPUs            int
	MemoryMiB       int
	DiskGiB         int
	User            string
	SSHKeyFile      string
	Volumes         []string
	ConsolePassword string
	Keymap          string
	ExtraSSHKeys    []string
	Artex           bool
}

// VMInfo is a live view of a VM for `list` and the TUI.
type VMInfo struct {
	Name      string
	State     string
	GUI       bool
	NetMode   string
	CPUs      int
	MemoryMiB int
	IP        string
}

// StartResult is returned after a VM is started and SSH is reachable.
type StartResult struct {
	IP       string
	Duration time.Duration
}

// CheckItem is one prerequisite check line.
type CheckItem struct {
	OK      bool
	Label   string
	Detail  string
	Missing bool
}
