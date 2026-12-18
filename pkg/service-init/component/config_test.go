package component

import (
	"testing"

	"yunion.io/x/onecloud/pkg/cloudcommon/options"

	"yunion.io/x/onecloud-operator/pkg/apis/onecloud/v1alpha1"
	mgrconfig "yunion.io/x/onecloud-operator/pkg/manager/config"
)

type testServiceOptions struct {
	options.CommonOptions

	MyOption    string `default:"foo"`
	OtherOption string `default:"bar"`
}

func TestSplitConfig(t *testing.T) {
	opt := &testServiceOptions{}
	opt.MyOption = "baz"           // explicitly set, allowed in remote config
	opt.OtherOption = "bar"        // default value, should be dropped
	opt.Port = 8899                // local only option
	opt.TimeZone = "Asia/Shanghai" // local only common option with default value

	local, remote := SplitConfig(opt)

	mustContain := []string{"my_option", "port", "time_zone"}
	for _, k := range mustContain {
		if !local.Contains(k) {
			t.Errorf("local config should contain %q", k)
		}
	}
	if local.Contains("other_option") {
		t.Errorf("local config should not contain default value option %q", "other_option")
	}
	if !remote.Contains("my_option") {
		t.Errorf("remote config should contain %q", "my_option")
	}
	for _, k := range []string{"other_option", "port", "time_zone"} {
		if remote.Contains(k) {
			t.Errorf("remote config should not contain %q", k)
		}
	}
}

func TestSplitConfigNonStruct(t *testing.T) {
	local, remote := SplitConfig("not-a-struct")
	if local.String() != `"not-a-struct"` {
		t.Errorf("unexpected local config: %s", local.String())
	}
	if remote.Length() != 0 {
		t.Errorf("remote config should be empty, got %s", remote.String())
	}

	local, remote = SplitConfig(nil)
	if local.String() != "null" {
		t.Errorf("unexpected local config for nil: %s", local.String())
	}
	if remote.Length() != 0 {
		t.Errorf("remote config should be empty for nil, got %s", remote.String())
	}

	local, remote = SplitConfig(map[string]interface{}{"foo": "bar"})
	if !local.Contains("foo") {
		t.Errorf("local config should contain foo")
	}
	if remote.Length() != 0 {
		t.Errorf("remote config should be empty for map, got %s", remote.String())
	}
}

func TestServiceConfigTargets(t *testing.T) {
	cases := map[v1alpha1.ComponentType]struct {
		name string
		typ  string
	}{
		v1alpha1.GlanceComponentType:     {"glance", "image"},
		v1alpha1.RegionComponentType:     {"region2", "compute_v2"},
		v1alpha1.SchedulerComponentType:  {"region2", "compute_v2"},
		v1alpha1.ApiMapComponentType:     {"apimap", "apimap"},
		v1alpha1.APIGatewayComponentType: {"yunionapi", "yunionapi"},
	}
	for cType, expected := range cases {
		name, typ, ok := GetServiceConfigTarget(cType)
		if !ok {
			t.Errorf("component %q should have service config target", cType)
			continue
		}
		if name != expected.name || typ != expected.typ {
			t.Errorf("component %q target = (%q, %q), want (%q, %q)", cType, name, typ, expected.name, expected.typ)
		}
	}
	if IsServiceConfigComponent(v1alpha1.HostComponentType) {
		t.Errorf("host agent should not use remote service config")
	}
}

func TestFilterConfigKeepsRequiredOptions(t *testing.T) {
	oc := &v1alpha1.OnecloudCluster{}
	oc.Spec.Region = "region0"
	oc.Spec.Zone = "zone0"
	oc.Spec.LoadBalancerEndpoint = "lb.example.com"
	oc.Spec.ProductVersion = v1alpha1.ProductVersionFullStack
	oc.Spec.Keystone.BootstrapPassword = "secret-password"
	oc.Spec.RegionServer.DNSDomain = "example.com"
	cfg := mgrconfig.NewClusterConfig()

	// keystone bootstrap password can only be set in the local config
	kopt, err := NewKeystone().GetConfig(oc, cfg)
	if err != nil {
		t.Fatalf("get keystone config: %v", err)
	}
	klocal := FilterConfig(kopt)
	if passwd, err := klocal.GetString("bootstrap_admin_user_password"); err != nil || passwd != "secret-password" {
		t.Errorf("keystone bootstrap password = %q, err = %v", passwd, err)
	}
	if reset, err := klocal.Bool("reset_admin_user_password"); err != nil || !reset {
		t.Errorf("keystone reset admin password = %v, err = %v", reset, err)
	}
	for _, k := range []string{"help", "version", "config", "pid_file"} {
		if klocal.Contains(k) {
			t.Errorf("local config should not contain cli only option %q", k)
		}
	}

	// glance enable_remote_executor is local only
	gopt, err := NewGlance().GetConfig(oc, cfg)
	if err != nil {
		t.Fatalf("get glance config: %v", err)
	}
	glocal, gremote := SplitConfig(gopt)
	if !glocal.Contains("enable_remote_executor") {
		t.Errorf("glance local config should contain enable_remote_executor")
	}
	if gremote.Contains("enable_remote_executor") {
		t.Errorf("glance remote config should not contain enable_remote_executor")
	}
	if !gremote.Contains("filesystem_store_datadir") {
		t.Errorf("glance remote config should contain filesystem_store_datadir")
	}

	// region dns options are operator managed and can be stored remotely
	ropt, err := NewRegion().GetConfig(oc, cfg)
	if err != nil {
		t.Fatalf("get region config: %v", err)
	}
	_, rremote := SplitConfig(ropt)
	if !rremote.Contains("dns_domain") || !rremote.Contains("dns_server") {
		t.Errorf("region remote config should contain dns options, got %v", rremote.SortedKeys())
	}

	// webconsole api_server is a common option and must be kept locally
	wopt, err := NewWebconsole().GetConfig(oc, cfg)
	if err != nil {
		t.Fatalf("get webconsole config: %v", err)
	}
	wlocal, wremote := SplitConfig(wopt)
	if !wlocal.Contains("api_server") {
		t.Errorf("webconsole local config should contain api_server")
	}
	if wremote.Contains("api_server") {
		t.Errorf("webconsole remote config should not contain api_server")
	}
}
