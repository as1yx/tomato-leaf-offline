//go:build !windows

package board

// usbIDLookup is not needed on the other platforms: their port names carry
// the USB identifiers already.
func usbIDLookup() func(string) (int, int) {
	return func(string) (int, int) { return 0, 0 }
}
