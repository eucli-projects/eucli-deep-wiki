package instclient

// Lease 是 eucli-inst 租约记录中验证需要的字段。
//
// 字段名与 eucli-inst 的 camelCase JSON 一一对应，未用到的字段不声明。
type Lease struct {
	LeaseID   string            `json:"leaseId"`
	Name      *string           `json:"name"`
	App       string            `json:"app"`
	State     string            `json:"state"`
	Instance  string            `json:"instance"`
	RepoRoot  string            `json:"repoRoot"`
	Ports     map[string]uint16 `json:"ports"`
	Dirs      LeaseDirs         `json:"dirs"`
	Processes []ProcessStatus   `json:"processes"`
}

// LeaseDirs 是租约独占的一组隔离目录，值均为绝对路径。
type LeaseDirs struct {
	Root     string `json:"root"`
	Data     string `json:"data"`
	Temp     string `json:"temp"`
	Logs     string `json:"logs"`
	UserData string `json:"userData"`
	Evidence string `json:"evidence"`
}

// ProcessStatus 是一个受托管进程的可观测状态。
type ProcessStatus struct {
	Name     string  `json:"name"`
	PID      *uint32 `json:"pid"`
	Running  bool    `json:"running"`
	ExitCode *int    `json:"exitCode"`
	LogFile  string  `json:"logFile"`
	Ready    bool    `json:"ready"`
}

// DownResult 是 down 的完整结果：最终租约记录与零污染核验报告。
type DownResult struct {
	Lease         Lease          `json:"lease"`
	ProtectReport *ProtectReport `json:"protectReport"`
}

// ProtectReport 是一次零污染核验的结论。
type ProtectReport struct {
	Clean       bool            `json:"clean"`
	Directories []DirectoryDiff `json:"directories"`
	Git         *GitDiff        `json:"git"`
}

// DirectoryDiff 是某个受保护目录在验证前后的差异。
type DirectoryDiff struct {
	Path     string   `json:"path"`
	Added    []string `json:"added"`
	Removed  []string `json:"removed"`
	Modified []string `json:"modified"`
}

// GitDiff 是仓库工作区在验证前后的状态比对。
type GitDiff struct {
	CleanBefore  bool     `json:"cleanBefore"`
	CleanAfter   bool     `json:"cleanAfter"`
	BeforeStatus []string `json:"beforeStatus"`
	AfterStatus  []string `json:"afterStatus"`
	Changed      bool     `json:"changed"`
}

// RunSummary 是一次性托管 run 的汇总。
type RunSummary struct {
	LeaseID      string            `json:"leaseId"`
	Instance     string            `json:"instance"`
	Evidence     string            `json:"evidence"`
	Ports        map[string]uint16 `json:"ports"`
	CommandExit  int               `json:"commandExit"`
	ProtectClean bool              `json:"protectClean"`
}

// ValidationSummary 是离线清单校验的结论。
type ValidationSummary struct {
	ManifestPath  string   `json:"manifestPath"`
	App           string   `json:"app"`
	Profile       *string  `json:"profile"`
	Ports         []string `json:"ports"`
	Processes     int      `json:"processes"`
	RenderTargets int      `json:"renderTargets"`
}
