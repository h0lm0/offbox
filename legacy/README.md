# legacy/

Unmaintained archives:

- `terraform/`: Terraform deployment of the original POC (single Fedora Cloud
  XFCE VM), replaced by the Go `offbox` CLI.
- `python/`: old Python network helper (`offbox-net-helper` archive), replaced by the
  Go binary `cmd/pwnbox-net-helper` installed by `./offbox setup`.
- `vm1`, `vm1.pub`: legacy key pair generated for the Terraform POC, unused by
  `offbox` (which manages its own key in `.state/keys/`).
