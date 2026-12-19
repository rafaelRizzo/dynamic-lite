package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	bthprops        = windows.NewLazySystemDLL("bthprops.cpl")
	btFindFirst     = bthprops.NewProc("BluetoothFindFirstDevice")
	btFindNext      = bthprops.NewProc("BluetoothFindNextDevice")
	btFindClose     = bthprops.NewProc("BluetoothFindDeviceClose")
	getDeviceProp   = windows.NewLazySystemDLL("setupapi.dll").NewProc("SetupDiGetDevicePropertyW")
	keyName         = propKey(0xb725f130, 0x47ef, 0x101a, [8]byte{0xa5, 0xf1, 0x02, 0x60, 0x8c, 0x9e, 0xeb, 0xac}, 10)
	keyBattery      = propKey(0x104ea319, 0x6ee2, 0x4701, [8]byte{0xbd, 0x47, 0x8d, 0xdb, 0xf4, 0x25, 0xbb, 0xe5}, 2)
	keyBTHConnected = propKey(0x83da6326, 0x97a6, 0x4088, [8]byte{0x94, 0x53, 0xa1, 0x92, 0x3f, 0x57, 0x3b, 0x29}, 15)
)

func propKey(d1 uint32, d2, d3 uint16, d4 [8]byte, pid uint32) windows.DEVPROPKEY {
	return windows.DEVPROPKEY{FmtID: windows.DEVPROPGUID(windows.GUID{Data1: d1, Data2: d2, Data3: d3, Data4: d4}),
		PID: windows.DEVPROPID(pid)}
}

// pairedClassic lista os clássicos pareados, sem procurar aparelhos novos.
func pairedClassic() (out []btNode) {
	params := struct {
		size                                                  uint32
		authenticated, remembered, unknown, connected, search int32
		timeout                                               uint8
		radio                                                 uintptr
	}{authenticated: 1, remembered: 1, connected: 1}
	params.size = uint32(unsafe.Sizeof(params))
	var info struct {
		size                                 uint32
		address                              uint64
		class                                uint32
		connected, remembered, authenticated int32
		lastSeen, lastUsed                   windows.Systemtime
		name                                 [248]uint16
	}
	info.size = uint32(unsafe.Sizeof(info))
	if btFindFirst.Find() != nil {
		return nil // sem suporte a Bluetooth
	}
	find, _, _ := btFindFirst.Call(uintptr(unsafe.Pointer(&params)), uintptr(unsafe.Pointer(&info)))
	if find == 0 {
		return nil
	}
	defer btFindClose.Call(find)
	for {
		out = append(out, btNode{
			id:        fmt.Sprintf("%012x", info.address&0xffffffffffff),
			name:      windows.UTF16ToString(info.name[:]),
			connected: info.connected != 0,
		})
		if ok, _, _ := btFindNext.Call(find, uintptr(unsafe.Pointer(&info))); ok == 0 {
			return out
		}
	}
}

// property lê uma propriedade do nó; nil se não existir.
func property(set windows.DevInfo, data *windows.DevInfoData, key windows.DEVPROPKEY) []byte {
	var kind, size uint32
	buf := make([]byte, 512)
	ok, _, _ := getDeviceProp.Call(uintptr(set), uintptr(unsafe.Pointer(data)), uintptr(unsafe.Pointer(&key)),
		uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&size)), 0)
	if ok == 0 || size == 0 || int(size) > len(buf) {
		return nil
	}
	return buf[:size]
}

func utf16Bytes(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
}

// presentNodes lista os nós PnP Bluetooth presentes. Pareado e desligado não tem nó presente.
func presentNodes() (out []btNode) {
	for _, enumerator := range []string{"BTHENUM", "BTHLE", "BTHLEDevice"} {
		set, err := windows.SetupDiGetClassDevsEx(nil, enumerator, 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
		if err != nil {
			continue
		}
		for i := 0; ; i++ {
			data, err := set.EnumDeviceInfo(i)
			if err != nil {
				break
			}
			id, err := set.DeviceInstanceID(data)
			if err != nil {
				continue
			}
			node := btNode{id: id, name: utf16Bytes(property(set, data, keyName))}
			if v := property(set, data, keyBattery); len(v) == 1 {
				level := int(v[0])
				node.battery = &level
			}
			v := property(set, data, keyBTHConnected)
			node.connected = len(v) == 1 && v[0] != 0
			out = append(out, node)
		}
		_ = set.Close()
	}
	return out
}
