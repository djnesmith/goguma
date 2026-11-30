package daemon

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/junnam586/goguma/internal/model"
)

func TestStatusAdvertisesOptionalCapabilities(t *testing.T) {
	d := testDaemon(t)
	b, err := json.Marshal(d.Status())
	if err != nil {
		t.Fatal(err)
	}
	var st model.Status
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	if st.SchemaVersion != 1 || !st.DaemonRunning {
		t.Fatal("advertising capabilities changed the existing status contract")
	}
	for _, capability := range []string{model.CapabilityKeepAwakeExtend, model.CapabilityKeepDisplayAwake} {
		if !slices.Contains(st.Capabilities, capability) {
			t.Errorf("status JSON does not advertise %q: %s", capability, b)
		}
	}
}
