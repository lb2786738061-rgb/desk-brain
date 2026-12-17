//go:build windows

package main

import "unsafe"

// Media / volume key injection. SendInput with VK_MEDIA_* and
// VK_VOLUME_* virtual keys is honoured by Windows itself (volume
// mixer + on-screen display) and by media players listening for
// app commands, so no per-player integration is needed. keybd_event
// is the fallback if SendInput refuses (e.g. UIPI).

var (
	procSendInput  = user32.NewProc("SendInput")
	procKeybdEvent = user32.NewProc("keybd_event")
)

const keyEventFKeyUp = 0x0002

// INPUT / KEYBDINPUT layout for 64-bit Windows: INPUT is 40 bytes
// (type + padding + 32-byte union); KEYBDINPUT is 20 bytes inside
// that union, padded here to the full union size.
type keyboardInput struct {
	Vk        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
	_         [12]byte
}

type inputEvent struct {
	Type uint32
	_    uint32
	Ki   keyboardInput
}

func init() {
	mediaKeyHook = injectMediaKey
}

// injectMediaKey taps one virtual key (down + up) as a single
// SendInput batch so players never see a stuck key.
func injectMediaKey(vk uint16) {
	inputs := [2]inputEvent{
		{Type: 1, Ki: keyboardInput{Vk: vk}}, // INPUT_KEYBOARD, key down
		{Type: 1, Ki: keyboardInput{Vk: vk, Flags: keyEventFKeyUp}},
	}
	r, _, _ := procSendInput.Call(2,
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputEvent{}))
	if r == 0 {
		procKeybdEvent.Call(uintptr(vk), 0, 0, 0)
		procKeybdEvent.Call(uintptr(vk), 0, keyEventFKeyUp, 0)
	}
}
