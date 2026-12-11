package instclient

import "context"

// UpOptions 是拉起隔离实例所需的参数。
type UpOptions struct {
	// RepoRoot 是仓库根目录，清单里的相对路径都相对它解析。
	RepoRoot string
	// Manifest 是显式清单路径；留空时按 eucli-inst 的默认发现顺序查找。
	Manifest string
	// Profile 是要应用的清单画像。
	Profile string
	// Name 是长期保留的租约名；留空表示受 TTL 约束的临时租约。
	Name string
	// TTLSeconds 是租约有效期；0 表示使用服务端默认值。
	TTLSeconds int
	// Vars 是清单里 {{var.*}} 的取值。
	Vars map[string]string
}

// Up 拉起隔离实例并等待整棵进程树就绪。
func (c *Client) Up(ctx context.Context, options UpOptions) (Lease, error) {
	args := []string{"up", "--json"}
	args = launchSpec{
		repoRoot:   options.RepoRoot,
		manifest:   options.Manifest,
		profile:    options.Profile,
		name:       options.Name,
		ttlSeconds: options.TTLSeconds,
		vars:       options.Vars,
	}.appendTo(args)
	return invoke[Lease](ctx, c, args)
}

// Down 停止隔离实例并执行零污染核验。
func (c *Client) Down(ctx context.Context, idOrName string, purgeEvidence bool) (DownResult, error) {
	args := []string{"down", "--json"}
	if purgeEvidence {
		args = append(args, "--purge-evidence")
	}
	args = append(args, idOrName)
	return invoke[DownResult](ctx, c, args)
}

// List 列出全部已知租约。
func (c *Client) List(ctx context.Context) ([]Lease, error) {
	return invoke[[]Lease](ctx, c, []string{"ls", "--json"})
}

// RunOptions 是一次性托管 run 所需的参数。
type RunOptions struct {
	// RepoRoot 是仓库根目录，清单里的相对路径都相对它解析。
	RepoRoot string
	// Manifest 是显式清单路径；留空时按 eucli-inst 的默认发现顺序查找。
	Manifest string
	// Profile 是要应用的清单画像。
	Profile string
	// TTLSeconds 是租约有效期；0 表示使用服务端默认值。
	TTLSeconds int
	// Vars 是清单里 {{var.*}} 的取值。
	Vars map[string]string
	// PurgeEvidence 为真时运行结束后删除证据目录。
	PurgeEvidence bool
	// Command 是被托管的命令，至少一个元素。
	Command []string
}

// Run 在完整托管的实例内运行一条命令，结束后必定停机并做零污染核验。
func (c *Client) Run(ctx context.Context, options RunOptions) (RunSummary, error) {
	args := []string{"run", "--json"}
	if options.PurgeEvidence {
		args = append(args, "--purge-evidence")
	}
	args = launchSpec{
		repoRoot:   options.RepoRoot,
		manifest:   options.Manifest,
		profile:    options.Profile,
		ttlSeconds: options.TTLSeconds,
		vars:       options.Vars,
	}.appendTo(args)
	args = append(args, "--")
	args = append(args, options.Command...)
	return invoke[RunSummary](ctx, c, args)
}

// Validate 离线校验接入清单，不连接服务端。
func (c *Client) Validate(ctx context.Context, repoRoot string, manifest string) (ValidationSummary, error) {
	args := []string{"validate", "--json"}
	if repoRoot != "" {
		args = append(args, "--repo", repoRoot)
	}
	if manifest != "" {
		args = append(args, "--manifest", manifest)
	}
	return invoke[ValidationSummary](ctx, c, args)
}
