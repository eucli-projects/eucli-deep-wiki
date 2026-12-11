package instclient

import (
	"sort"
	"strconv"
)

// launchSpec 是 up、run 与 lease acquire 共用的启动参数集合。
//
// 把「怎么拼参数」收在一处：变量按名字排序，同一份输入永远得到同一条命令，
// 既方便断言也方便阅读。
type launchSpec struct {
	repoRoot   string
	manifest   string
	profile    string
	name       string
	ttlSeconds int
	vars       map[string]string
}

// appendTo 把非零字段按固定顺序追加到参数列表。
func (spec launchSpec) appendTo(args []string) []string {
	if spec.repoRoot != "" {
		args = append(args, "--repo", spec.repoRoot)
	}
	if spec.manifest != "" {
		args = append(args, "--manifest", spec.manifest)
	}
	if spec.profile != "" {
		args = append(args, "--profile", spec.profile)
	}
	if spec.name != "" {
		args = append(args, "--name", spec.name)
	}
	if spec.ttlSeconds > 0 {
		args = append(args, "--ttl", strconv.Itoa(spec.ttlSeconds))
	}

	keys := make([]string, 0, len(spec.vars))
	for key := range spec.vars {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		args = append(args, "--var", key+"="+spec.vars[key])
	}
	return args
}
