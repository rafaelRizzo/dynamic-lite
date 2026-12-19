package main

// Bateria dos aparelhos Bluetooth pareados. O Windows grava o nível num nó PnP do aparelho (o do serviço
// Handsfree nos fones clássicos, o próprio nó nos LE): os dois são cruzados pelo endereço.

import (
	"cmp"
	"slices"
	"strings"
)

type BluetoothBattery struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Battery   *int   `json:"battery"` // 0-100, null se o aparelho não informa
	Connected bool   `json:"connected"`
}

type btNode struct {
	id, name  string
	battery   *int
	connected bool
}

func isHexMac(s string) bool {
	return len(s) == 12 && !strings.ContainsFunc(s, func(r rune) bool { return !strings.ContainsRune("0123456789abcdef", r) })
}

// macOfPnP: `BTHENUM\{...}\8&172c578d&0&D412F154E632_C00000000` ou `BTHLE\Dev_d0622ccb5b6f\...`.
func macOfPnP(id string) string {
	lower := strings.ToLower(id)
	mac := ""
	if i := strings.Index(lower, "dev_"); i >= 0 {
		if len(lower) >= i+16 {
			mac = lower[i+4 : i+16]
		}
	} else {
		mac, _, _ = strings.Cut(lower[strings.LastIndexByte(lower, '&')+1:], "_")
	}
	if !isHexMac(mac) {
		return ""
	}
	return mac
}

// mergeBluetooth junta os clássicos pareados com os nós PnP presentes: conectados primeiro, depois por nome.
// Aparelho sem nó presente está desligado, mesmo que o Windows diga o contrário.
func mergeBluetooth(classic, nodes []btNode) []BluetoothBattery {
	levels, present := map[string]*int{}, map[string]bool{}
	for _, n := range nodes {
		mac := macOfPnP(n.id)
		if mac == "" {
			continue
		}
		present[mac] = true
		if n.battery != nil && *n.battery <= 100 {
			levels[mac] = n.battery
		}
	}
	out := []BluetoothBattery{}
	index := map[string]int{}
	add := func(mac, name string, connected bool) {
		if i, ok := index[mac]; ok {
			out[i].Connected = out[i].Connected || connected
		} else if strings.TrimSpace(name) != "" {
			index[mac] = len(out)
			out = append(out, BluetoothBattery{ID: mac, Name: name, Connected: connected})
		}
	}
	for _, d := range classic {
		add(d.id, d.name, d.connected && present[d.id])
	}
	for _, n := range nodes {
		// só o nó do próprio aparelho LE o representa; os de serviço só trazem a bateria
		if lower := strings.ToLower(n.id); strings.HasPrefix(lower, `bthle\dev_`) {
			add(macOfPnP(n.id), n.name, n.connected)
		}
	}
	for i, d := range out {
		if d.Connected {
			out[i].Battery = levels[d.ID] // o nó guarda o último nível mesmo desligado
		}
	}
	slices.SortStableFunc(out, func(a, b BluetoothBattery) int {
		if a.Connected != b.Connected {
			if a.Connected {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

func (a *App) BluetoothBatteries() []BluetoothBattery {
	return mergeBluetooth(pairedClassic(), presentNodes())
}
