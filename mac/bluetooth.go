package main

import (
	"cmp"
	"encoding/json"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// Bateria dos aparelhos Bluetooth pareados, juntando system_profiler, pmset e IORegistry.

type BluetoothBattery struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Battery   *int   `json:"battery"` // 0-100, null se o aparelho não informa
	Connected bool   `json:"connected"`
}

func percent(v string) *int {
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(v), "%"))
	if err != nil || n < 0 || n > 100 {
		return nil
	}
	return &n
}

// batteryOf: fones com dois lados informam esquerdo e direito; vale o pior.
func batteryOf(props map[string]any) *int {
	text := func(k string) string { v, _ := props[k].(string); return v }
	if main := percent(text("device_batteryLevelMain")); main != nil {
		return main
	}
	var worst *int
	for _, k := range []string{"device_batteryLevelLeft", "device_batteryLevelRight"} {
		if p := percent(text(k)); p != nil && (worst == nil || *p < *worst) {
			worst = p
		}
	}
	return worst
}

// parseProfiler: conectados primeiro, depois por nome.
func parseProfiler(raw []byte) []BluetoothBattery {
	var root struct {
		Controllers []map[string]json.RawMessage `json:"SPBluetoothDataType"`
	}
	out := []BluetoothBattery{}
	if json.Unmarshal(raw, &root) != nil {
		return out
	}
	for _, c := range root.Controllers {
		for key, connected := range map[string]bool{"device_connected": true, "device_not_connected": false} {
			// cada item é um objeto de uma chave só: { "Nome": { propriedades } }
			var list []map[string]map[string]any
			if json.Unmarshal(c[key], &list) != nil {
				continue
			}
			for _, item := range list {
				for name, props := range item {
					id, _ := props["device_address"].(string)
					out = append(out, BluetoothBattery{ID: cmp.Or(id, name), Name: name, Battery: batteryOf(props), Connected: connected})
				}
			}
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

// parseAccps: fones HFP/A2DP só aparecem em `pmset -g accps`: " -AZ09 (id=123)\t90%; discharging".
func parseAccps(text string) map[string]int {
	m := map[string]int{}
	for _, line := range strings.Split(text, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "-")
		if !ok {
			continue
		}
		name, rest, ok := strings.Cut(rest, " (id=")
		if !ok {
			continue
		}
		_, rest, _ = strings.Cut(rest, "\t")
		pct, _, _ := strings.Cut(rest, "%")
		if p := percent(pct); p != nil {
			m[name] = *p
		}
	}
	return m
}

// addrKey: "BC:D0:74" e "bc-d0-74" viram "bcd074".
func addrKey(a string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("0123456789abcdef", r) {
			return r
		}
		return -1
	}, strings.ToLower(a))
}

// parseIoreg: mouse/teclado/trackpad Apple só informam a bateria no IORegistry.
func parseIoreg(text string) map[string]int {
	out := map[string]int{}
	var addr string
	var pct *int
	flush := func() {
		if addr != "" && pct != nil {
			out[addr] = *pct
		}
		addr, pct = "", nil
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "+-o ") {
			flush()
		} else if _, v, ok := strings.Cut(line, `"BatteryPercent" = `); ok {
			pct = percent(v)
		} else if _, v, ok := strings.Cut(line, `"DeviceAddress" = `); ok {
			addr = addrKey(strings.Trim(strings.TrimSpace(v), `"`))
		}
	}
	flush()
	return out
}

func output(program string, args ...string) []byte {
	out, err := exec.Command(program, args...).Output()
	if err != nil {
		return nil
	}
	return out
}

func (a *App) BluetoothBatteries() []BluetoothBattery {
	devices := parseProfiler(output("/usr/sbin/system_profiler", "SPBluetoothDataType", "-json"))
	missing := func(d BluetoothBattery) bool { return d.Connected && d.Battery == nil }
	if !slices.ContainsFunc(devices, missing) {
		return devices
	}
	accps := parseAccps(string(output("/usr/bin/pmset", "-g", "accps")))
	hid := parseIoreg(string(output("/usr/sbin/ioreg", "-r", "-k", "BatteryPercent", "-l")))
	for i, d := range devices {
		if !missing(d) {
			continue
		}
		if p, ok := hid[addrKey(d.ID)]; ok {
			devices[i].Battery = &p
		} else if p, ok := accps[d.Name]; ok {
			devices[i].Battery = &p
		}
	}
	return devices
}
