package component

import (
	"reflect"

	"yunion.io/x/jsonutils"
	"yunion.io/x/log"
	"yunion.io/x/structarg"

	identityapi "yunion.io/x/onecloud/pkg/apis/identity"

	"yunion.io/x/onecloud-operator/pkg/apis/onecloud/v1alpha1"
)

// serviceConfigTarget describes the keystone service whose config the
// component loads at startup. A component is only eligible for remote service
// config when its service calls common_options.StartOptionManager.
type serviceConfigTarget struct {
	serviceName string
	serviceType string
}

// serviceConfigTargets maps a component to the keystone service that holds
// its remote service config. Note that the scheduler service reads the config
// of the compute (region) service, so it shares the region target.
var serviceConfigTargets = map[v1alpha1.ComponentType]serviceConfigTarget{
	v1alpha1.AiProxyComponentType:        {serviceName: "aiproxy", serviceType: "aiproxy"},
	v1alpha1.AnsibleServerComponentType:  {serviceName: "ansible", serviceType: "ansible"},
	v1alpha1.APIGatewayComponentType:     {serviceName: "yunionapi", serviceType: "yunionapi"},
	v1alpha1.ApiMapComponentType:         {serviceName: "apimap", serviceType: "apimap"},
	v1alpha1.BaremetalAgentComponentType: {serviceName: "baremetal", serviceType: "baremetal"},
	v1alpha1.CloudeventComponentType:     {serviceName: "cloudevent", serviceType: "cloudevent"},
	v1alpha1.CloudIdComponentType:        {serviceName: "cloudid", serviceType: "cloudid"},
	v1alpha1.CloudmonComponentType:       {serviceName: "cloudmon", serviceType: "cloudmon"},
	v1alpha1.GlanceComponentType:         {serviceName: "glance", serviceType: "image"},
	v1alpha1.LLMComponentType:            {serviceName: "llm", serviceType: "llm"},
	v1alpha1.LoggerComponentType:         {serviceName: "log", serviceType: "log"},
	v1alpha1.NotifyComponentType:         {serviceName: "notify", serviceType: "notify"},
	v1alpha1.RegionComponentType:         {serviceName: "region2", serviceType: "compute_v2"},
	v1alpha1.SchedulerComponentType:      {serviceName: "region2", serviceType: "compute_v2"},
	v1alpha1.VpcAgentComponentType:       {serviceName: "vpcagent", serviceType: "vpcagent"},
	v1alpha1.WebconsoleComponentType:     {serviceName: "webconsole", serviceType: "webconsole"},
	v1alpha1.YunionconfComponentType:     {serviceName: "yunionconf", serviceType: "yunionconf"},
}

// IsServiceConfigComponent returns true when the component service can load
// part of its options from the keystone service config.
func IsServiceConfigComponent(cType v1alpha1.ComponentType) bool {
	_, ok := serviceConfigTargets[cType]
	return ok
}

// GetServiceConfigTarget returns the keystone service that holds the remote
// config of the component.
func GetServiceConfigTarget(cType v1alpha1.ComponentType) (serviceName, serviceType string, ok bool) {
	target, ok := serviceConfigTargets[cType]
	if !ok {
		return "", "", false
	}
	return target.serviceName, target.serviceType, true
}

var localOnlyOptionSet = func() map[string]struct{} {
	merged := identityapi.MergeServiceConfigOptions(identityapi.CommonWhitelistOptionMap, identityapi.ServiceBlacklistOptionMap)
	ret := make(map[string]struct{})
	for _, k := range merged["default"] {
		ret[k] = struct{}{}
	}
	return ret
}()

func isLocalOnlyOption(key string) bool {
	_, ok := localOnlyOptionSet[key]
	return ok
}

// cliOnlyOptions are options which can only be passed from the command line
// and are useless in a config file.
var cliOnlyOptions = map[string]struct{}{
	"help":     {},
	"version":  {},
	"config":   {},
	"pid_file": {},
}

func isCLIOnlyOption(key string) bool {
	_, ok := cliOnlyOptions[key]
	return ok
}

// SplitConfig splits a component options object into:
//   - local: options that must be written to the local config file. This
//     contains options that are not allowed to be stored in the keystone
//     service config, plus options explicitly set by the operator.
//   - remote: options explicitly set by the operator that can be stored in
//     the keystone service config.
//
// Options that only have their default value are omitted, since both the
// operator and the service binary use the same option definitions.
func SplitConfig(opt interface{}) (local jsonutils.JSONObject, remote *jsonutils.JSONDict) {
	full := jsonutils.Marshal(opt)
	remote = jsonutils.NewDict()
	fullDict, ok := full.(*jsonutils.JSONDict)
	if !ok {
		return full, remote
	}

	defaults, ok := defaultConfig(opt)
	if !ok {
		// We don't know the default value of each field, so keep the complete
		// config to avoid dropping any option.
		return full, remote
	}

	localDict := jsonutils.NewDict()
	for _, k := range fullDict.SortedKeys() {
		val, err := fullDict.Get(k)
		if err != nil {
			continue
		}
		if isLocalOnlyOption(k) {
			if !isCLIOnlyOption(k) {
				localDict.Add(val, k)
			}
			continue
		}
		if defVal, err := defaults.Get(k); err == nil && val.Equals(defVal) {
			// Default value, no need to put it in either config.
			continue
		}
		localDict.Add(val, k)
		remote.Add(val, k)
	}
	return localDict, remote
}

// FilterConfig returns the options that must be written to the local config.
func FilterConfig(opt interface{}) jsonutils.JSONObject {
	local, _ := SplitConfig(opt)
	return local
}

// defaultConfig builds a new options object of the same type as opt and applies
// the default values from its struct tags.
func defaultConfig(opt interface{}) (dict *jsonutils.JSONDict, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			log.Warningf("recover from panic while building default config: %v", r)
			dict, ok = nil, false
		}
	}()

	t := reflect.TypeOf(opt)
	if t == nil {
		return nil, false
	}
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, false
	}
	v := reflect.New(t)
	parser, err := structarg.NewArgumentParser(v.Interface(), "", "", "")
	if err != nil {
		return nil, false
	}
	parser.SetDefault()
	d, ok := jsonutils.Marshal(v.Interface()).(*jsonutils.JSONDict)
	if !ok {
		return nil, false
	}
	return d, true
}
