package core

import (
	"fmt"
	"os"
	"strings"
)

func xmlEscape(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		"'", "&apos;",
		"\"", "&quot;",
	)
	return replacer.Replace(s)
}

// RenderDomainXML generates the libvirt domain XML for a VM.
func RenderDomainXML(meta Meta) string {
	mem := meta.MemoryMiB
	if mem == 0 {
		mem = DefaultMemoryMiB
	}
	vcpus := meta.CPUs
	if vcpus == 0 {
		vcpus = DefaultVCPUs
	}
	volumes := VolumesForMeta(meta)
	var b strings.Builder
	fmt.Fprintf(&b, `<domain type='kvm'>
  <name>%s</name>
  <uuid>%s</uuid>
  <description>offbox disposable pentest VM (%s)</description>
  <memory unit='MiB'>%d</memory>
  <currentMemory unit='MiB'>%d</currentMemory>
  <vcpu placement='static'>%d</vcpu>
  <os>
    <type arch='x86_64' machine='q35'>hvm</type>
    <boot dev='hd'/>
  </os>
  <features>
    <acpi/>
    <apic/>
    <pae/>
  </features>
  <cpu mode='host-passthrough' check='none'/>
  <clock offset='utc'/>
  <on_poweroff>destroy</on_poweroff>
  <on_reboot>restart</on_reboot>
  <on_crash>destroy</on_crash>
`, xmlEscape(meta.Name), xmlEscape(meta.UUID), map[bool]string{true: "GUI", false: "CLI"}[meta.GUI], mem, mem, vcpus)
	if len(volumes) > 0 {
		b.WriteString("  <memoryBacking>\n    <source type='memfd'/>\n    <access mode='shared'/>\n  </memoryBacking>\n")
	}
	b.WriteString("  <devices>\n")
	fmt.Fprintf(&b, `    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2' discard='unmap'/>
      <source file='%s'/>
      <target dev='vda' bus='virtio'/>
    </disk>
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='%s'/>
      <target dev='sda' bus='sata'/>
      <readonly/>
    </disk>
    <interface type='network'>
      <mac address='%s'/>
      <source network='default'/>
      <model type='virtio'/>
    </interface>
    <serial type='pty'>
      <target port='0'/>
    </serial>
    <console type='pty'>
      <target type='serial' port='0'/>
    </console>
    <channel type='unix'>
      <target type='virtio' name='org.qemu.guest_agent.0'/>
    </channel>
    <rng model='virtio'>
      <backend model='random'>/dev/urandom</backend>
    </rng>
`, xmlEscape(vmDisk(meta.Name)), xmlEscape(vmSeed(meta.Name)), xmlEscape(meta.MAC))
	if meta.GUI {
		b.WriteString(`    <graphics type='spice' autoport='yes' listen='127.0.0.1'>
      <listen type='address' address='127.0.0.1'/>
    </graphics>
    <video>
      <model type='qxl' heads='1' primary='yes'/>
    </video>
    <channel type='spicevmc'>
      <target type='virtio' name='com.redhat.spice.0'/>
    </channel>
    <input type='tablet' bus='usb'/>
`)
	}
	for _, v := range volumes {
		fmt.Fprintf(&b, `    <filesystem type='mount' accessmode='passthrough'>
      <driver type='virtiofs'/>
      <source dir='%s'/>
      <target dir='%s'/>
`, xmlEscape(v.Source), xmlEscape(v.Tag))
		if v.ReadOnly {
			b.WriteString("      <readonly/>\n")
		}
		b.WriteString("    </filesystem>\n")
	}
	b.WriteString("  </devices>\n</domain>\n")
	return b.String()
}

// DefineDomain writes domain.xml and defines the libvirt domain.
func DefineDomain(meta Meta) error {
	xml := RenderDomainXML(meta)
	path := vmXML(meta.Name)
	if err := os.WriteFile(path, []byte(xml), 0o644); err != nil {
		return err
	}
	res, err := Virsh("define", path)
	if err != nil {
		return resultError("libvirt define failed", res, err)
	}
	return nil
}
