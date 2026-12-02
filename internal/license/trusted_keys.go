// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package license

// trustedKeyLines are the public keys that verify Garuda access keys, one
// "<key id>:<base64 public key>" per line, as printed by
// `garuda-license keygen`. Only public keys belong here; the private keys
// stay with Garuda and never enter this repository.
//
// Add a new line to rotate keys; remove a line to stop accepting every key
// signed with it.
var trustedKeyLines = []string{
	"2026-12:ijFH+nlSDDqcuW4fQ1R/7VHQ60Usx5u65c96ol6zBBs=", // the line keygen printed
}
