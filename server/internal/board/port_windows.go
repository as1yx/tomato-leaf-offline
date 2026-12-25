package board

import (
	"strconv"
	"strings"

	"go.bug.st/serial/enumerator"
)

// usbIDLookup builds a lookup for the USB identifiers of the serial ports.
// Windows reports the plain port name, so the identifiers have to come from
// the device instance id of the port. The ports are enumerated on every
// call, because a board may be plugged in while the server runs.
func usbIDLookup() func(string) (int, int) {
	details, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return func(string) (int, int) { return 0, 0 }
	}
	ids := make(map[string][2]int, len(details))
	for _, item := range details {
		vid, err := strconv.ParseInt(item.VID, 16, 32)
		if err != nil {
			continue
		}
		pid, err := strconv.ParseInt(item.PID, 16, 32)
		if err != nil {
			continue
		}
		ids[strings.ToUpper(item.Name)] = [2]int{int(vid), int(pid)}
	}
	return func(port string) (int, int) {
		found, ok := ids[strings.ToUpper(port)]
		if !ok {
			return 0, 0
		}
		return found[0], found[1]
	}
}
