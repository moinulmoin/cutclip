//go:build darwin

package machine

import (
	"os/exec"
	"regexp"
)

var uuidRegex = regexp.MustCompile(`"IOPlatformUUID"\s*=\s*"([^"]+)"`)

func platformMachineID() string {
	out, err := exec.Command("/usr/sbin/ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output()
	if err != nil {
		return ""
	}
	m := uuidRegex.FindSubmatch(out)
	if len(m) == 2 {
		return string(m[1])
	}
	return ""
}
