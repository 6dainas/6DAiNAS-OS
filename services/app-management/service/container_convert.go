package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/IceWhaleTech/CasaOS-AppManagement/codegen"
	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/IceWhaleTech/CasaOS-AppManagement/pkg/config"
	v1 "github.com/IceWhaleTech/CasaOS-AppManagement/service/v1"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
	"github.com/samber/lo"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

// Converting a single container to a Compose app (#224).
//
// The new app uses the same folders and the same Docker volumes. The old
// container is never deleted: it is stopped and renamed to <name>_old, so what
// it wrote outside its volumes stays too. If the app does not start, the old
// container gets its name back and runs again.

// ErrContainerNotConvertible marks a container that is left alone, with the
// reason in the message.
var ErrContainerNotConvertible = errors.New("this container can't be converted")

func notConvertible(reason string) error {
	return fmt.Errorf("%w: %s", ErrContainerNotConvertible, reason)
}

const (
	managedLabel        = "io.6dainas.managed"
	defaultShmSize      = 64 << 20
	oldContainerSuffix  = "_old"
	convertSettleTime   = 3 * time.Second
	convertRollbackTime = 2 * time.Minute
)

var notInProjectName = regexp.MustCompile(`[^a-z0-9_-]+`)

// composeProjectName makes a valid Compose project name from a container name.
func composeProjectName(containerName string) string {
	name := notInProjectName.ReplaceAllString(strings.ToLower(strings.TrimPrefix(containerName, "/")), "-")
	return strings.TrimLeft(name, "_-")
}

// ComposeAppFromContainer describes a container as a Compose app with one
// service. img is the image the container was made from: what the container
// only inherited from it is left out.
func ComposeAppFromContainer(info container.InspectResponse, img image.InspectResponse) (*codegen.ComposeApp, error) {
	if info.Config == nil || info.HostConfig == nil {
		return nil, notConvertible("Docker returned no settings for it")
	}
	cfg, host := info.Config, info.HostConfig

	switch {
	case cfg.Labels[api.ProjectLabel] != "":
		return nil, notConvertible("it already belongs to the Compose project " + cfg.Labels[api.ProjectLabel])
	case cfg.Labels[managedLabel] == "true":
		return nil, notConvertible("it is part of 6DAiNAS-OS")
	case host.AutoRemove:
		return nil, notConvertible("it was started with --rm, so Docker deletes it when it stops")
	case len(host.Links) > 0:
		return nil, notConvertible("it uses --link, which apps don't support")
	}
	for _, m := range host.Mounts {
		if m.VolumeOptions != nil && m.VolumeOptions.Subpath != "" {
			return nil, notConvertible("it mounts only a part of the volume " + m.Source)
		}
	}

	containerName := strings.TrimPrefix(info.Name, "/")
	name := composeProjectName(containerName)
	if name == "" {
		return nil, notConvertible("its name has no letter or digit")
	}

	service := types.ServiceConfig{
		Name:          name,
		ContainerName: containerName,
		Restart:       restartPolicy(host.RestartPolicy),
	}
	project := &codegen.ComposeApp{Name: name, Networks: types.Networks{}, Volumes: types.Volumes{}}

	convertProcess(&service, cfg, img)
	convertLimits(&service, host)
	convertMounts(project, &service, info)
	convertNetworks(project, &service, info)
	service.Ports = convertPorts(cfg, host)

	project.Services = types.Services{name: service}
	project.Extensions = types.Extensions{common.ComposeExtensionNameXCasaOS: convertedStoreInfo(name, info, service.Ports)}
	return project, nil
}

func restartPolicy(policy container.RestartPolicy) string {
	if policy.Name == container.RestartPolicyOnFailure && policy.MaximumRetryCount > 0 {
		return fmt.Sprintf("%s:%d", policy.Name, policy.MaximumRetryCount)
	}
	return string(policy.Name)
}

// convertProcess fills in what runs in the container and how.
func convertProcess(service *types.ServiceConfig, cfg *container.Config, img image.InspectResponse) {
	var (
		imageEnv, imageCmd, imageEntrypoint       []string
		imageUser, imageWorkingDir, imageStopSign string
		imageLabels                               map[string]string
	)
	if img.Config != nil {
		imageEnv, imageCmd, imageEntrypoint = img.Config.Env, img.Config.Cmd, img.Config.Entrypoint
		imageUser, imageWorkingDir, imageStopSign = img.Config.User, img.Config.WorkingDir, img.Config.StopSignal
		imageLabels = img.Config.Labels
	}

	service.Image = cfg.Image
	service.Tty = cfg.Tty
	service.StdinOpen = cfg.OpenStdin
	service.DomainName = cfg.Domainname

	// Another entrypoint drops the image's command, so both are written then.
	sameEntrypoint := slices.Equal(cfg.Entrypoint, imageEntrypoint)
	if !sameEntrypoint {
		service.Entrypoint = append(types.ShellCommand{}, cfg.Entrypoint...)
	}
	if !sameEntrypoint || !slices.Equal(cfg.Cmd, imageCmd) {
		if len(cfg.Cmd) > 0 {
			service.Command = append(types.ShellCommand{}, cfg.Cmd...)
		}
	}
	if cfg.User != imageUser {
		service.User = cfg.User
	}
	if cfg.WorkingDir != imageWorkingDir {
		service.WorkingDir = cfg.WorkingDir
	}
	if cfg.StopSignal != imageStopSign {
		service.StopSignal = cfg.StopSignal
	}
	if cfg.StopTimeout != nil {
		grace := types.Duration(time.Duration(*cfg.StopTimeout) * time.Second)
		service.StopGracePeriod = &grace
	}

	service.Environment = types.MappingWithEquals{}
	for _, entry := range cfg.Env {
		if slices.Contains(imageEnv, entry) {
			continue
		}
		key, value, hasValue := strings.Cut(entry, "=")
		if hasValue {
			service.Environment[key] = &value
		}
	}

	service.Labels = lo.OmitBy(cfg.Labels, func(key, value string) bool {
		inherited, ok := imageLabels[key]
		// The mark of an app from before Compose: with it the app would be
		// listed as one again.
		return (ok && inherited == value) || key == "casaos"
	})

	if hc := cfg.Healthcheck; hc != nil && !sameHealthcheck(hc, img) {
		service.HealthCheck = &types.HealthCheckConfig{
			Test:          types.HealthCheckTest(hc.Test),
			Interval:      optionalDuration(hc.Interval),
			Timeout:       optionalDuration(hc.Timeout),
			StartPeriod:   optionalDuration(hc.StartPeriod),
			StartInterval: optionalDuration(hc.StartInterval),
		}
		if hc.Retries > 0 {
			service.HealthCheck.Retries = lo.ToPtr(uint64(hc.Retries))
		}
	}
}

func sameHealthcheck(hc *container.HealthConfig, img image.InspectResponse) bool {
	if img.Config == nil || img.Config.Healthcheck == nil {
		return false
	}
	other := img.Config.Healthcheck
	return slices.Equal(hc.Test, other.Test) && hc.Interval == other.Interval && hc.Timeout == other.Timeout &&
		hc.StartPeriod == other.StartPeriod && hc.StartInterval == other.StartInterval && hc.Retries == other.Retries
}

func optionalDuration(value time.Duration) *types.Duration {
	if value == 0 {
		return nil
	}
	return lo.ToPtr(types.Duration(value))
}

// convertLimits fills in what the container may use and reach.
func convertLimits(service *types.ServiceConfig, host *container.HostConfig) {
	service.Privileged = host.Privileged
	service.ReadOnly = host.ReadonlyRootfs
	service.Init = host.Init
	service.CapAdd = host.CapAdd
	service.CapDrop = host.CapDrop
	service.SecurityOpt = host.SecurityOpt
	service.GroupAdd = host.GroupAdd
	service.Umask = host.Umask
	service.Runtime = host.Runtime
	if service.Runtime == "runc" {
		service.Runtime = "" // Docker's default
	}
	service.Pid = string(host.PidMode)
	service.Uts = string(host.UTSMode)
	service.UserNSMode = string(host.UsernsMode)
	if host.IpcMode != "private" {
		service.Ipc = string(host.IpcMode)
	}
	if host.CgroupnsMode == "host" {
		service.Cgroup = "host"
	}
	service.CgroupParent = host.CgroupParent
	service.OomScoreAdj = int64(host.OomScoreAdj)
	service.OomKillDisable = host.OomKillDisable != nil && *host.OomKillDisable

	service.CPUShares = host.CPUShares
	service.CPUS = float32(host.NanoCPUs) / 1e9
	service.CPUSet = host.CpusetCpus
	service.CPUPeriod = host.CPUPeriod
	service.CPUQuota = host.CPUQuota
	service.MemLimit = types.UnitBytes(host.Memory)
	service.MemReservation = types.UnitBytes(host.MemoryReservation)
	service.MemSwapLimit = types.UnitBytes(host.MemorySwap)
	if host.ShmSize != defaultShmSize {
		service.ShmSize = types.UnitBytes(host.ShmSize)
	}
	if host.PidsLimit != nil {
		service.PidsLimit = *host.PidsLimit
	}
	for _, limit := range host.Ulimits {
		if service.Ulimits == nil {
			service.Ulimits = map[string]*types.UlimitsConfig{}
		}
		service.Ulimits[limit.Name] = &types.UlimitsConfig{Soft: int(limit.Soft), Hard: int(limit.Hard)}
	}

	service.Devices = lo.Map(host.Devices, func(d container.DeviceMapping, _ int) types.DeviceMapping {
		return types.DeviceMapping{Source: d.PathOnHost, Target: d.PathInContainer, Permissions: d.CgroupPermissions}
	})
	service.DeviceCgroupRules = host.DeviceCgroupRules
	for _, request := range host.DeviceRequests {
		for _, capabilities := range request.Capabilities {
			service.Gpus = append(service.Gpus, types.DeviceRequest{
				Driver:       request.Driver,
				Count:        types.DeviceCount(request.Count),
				IDs:          request.DeviceIDs,
				Capabilities: capabilities,
				Options:      request.Options,
			})
		}
	}

	for _, server := range host.DNS {
		service.DNS = append(service.DNS, server.String())
	}
	service.DNSOpts = host.DNSOptions
	service.DNSSearch = host.DNSSearch
	if hosts, err := types.NewHostsList(host.ExtraHosts); err == nil && len(hosts) > 0 {
		service.ExtraHosts = hosts
	}
	service.Sysctls = host.Sysctls

	if host.LogConfig.Type != "" && (host.LogConfig.Type != "json-file" || len(host.LogConfig.Config) > 0) {
		service.Logging = &types.LoggingConfig{Driver: host.LogConfig.Type, Options: host.LogConfig.Config}
	}
}

// convertMounts keeps every folder and volume of the container. Volumes are
// external to the app, so Compose uses them as they are and neither creates
// them anew nor deletes them with the app.
func convertMounts(project *codegen.ComposeApp, service *types.ServiceConfig, info container.InspectResponse) {
	for _, m := range info.Mounts {
		volume := types.ServiceVolumeConfig{Type: string(m.Type), Target: m.Destination, ReadOnly: !m.RW}
		switch m.Type {
		case mount.TypeVolume:
			volume.Source = m.Name
			project.Volumes[m.Name] = types.VolumeConfig{Name: m.Name, External: true}
		case mount.TypeTmpfs:
			for _, spec := range info.HostConfig.Mounts {
				if spec.Target == m.Destination && spec.TmpfsOptions != nil {
					volume.Tmpfs = &types.ServiceVolumeTmpfs{
						Size: types.UnitBytes(spec.TmpfsOptions.SizeBytes),
						Mode: uint32(spec.TmpfsOptions.Mode),
					}
				}
			}
		default:
			volume.Source = m.Source
			if m.Propagation != "" && m.Propagation != mount.PropagationRPrivate {
				volume.Bind = &types.ServiceVolumeBind{Propagation: string(m.Propagation)}
			}
		}
		service.Volumes = append(service.Volumes, volume)
	}
	sort.Slice(service.Volumes, func(i, j int) bool { return service.Volumes[i].Target < service.Volumes[j].Target })

	for target, options := range info.HostConfig.Tmpfs {
		service.Tmpfs = append(service.Tmpfs, strings.TrimSuffix(target+":"+options, ":"))
	}
	sort.Strings(service.Tmpfs)
}

func convertNetworks(project *codegen.ComposeApp, service *types.ServiceConfig, info container.InspectResponse) {
	mode := info.HostConfig.NetworkMode
	shortID := info.ID[:min(12, len(info.ID))]
	if !mode.IsHost() && !mode.IsContainer() && info.Config.Hostname != shortID {
		service.Hostname = info.Config.Hostname
	}
	if !mode.IsUserDefined() {
		service.NetworkMode = string(mode)
		if mode == "" || mode == "default" {
			service.NetworkMode = "bridge"
		}
		return
	}

	service.Networks = map[string]*types.ServiceNetworkConfig{}
	attach := func(network string, settings *types.ServiceNetworkConfig) {
		service.Networks[network] = settings
		project.Networks[network] = types.NetworkConfig{Name: network, External: true}
	}
	if info.NetworkSettings != nil {
		for network, endpoint := range info.NetworkSettings.Networks {
			settings := &types.ServiceNetworkConfig{}
			if endpoint != nil {
				settings.Aliases = lo.Filter(endpoint.Aliases, func(alias string, _ int) bool {
					return alias != shortID && alias != service.ContainerName
				})
				settings.GatewayPriority = endpoint.GwPriority
				if ipam := endpoint.IPAMConfig; ipam != nil {
					if ipam.IPv4Address.IsValid() {
						settings.Ipv4Address = ipam.IPv4Address.String()
					}
					if ipam.IPv6Address.IsValid() {
						settings.Ipv6Address = ipam.IPv6Address.String()
					}
				}
			}
			attach(network, settings)
		}
	}
	if len(service.Networks) == 0 {
		attach(string(mode), nil)
	}
}

func convertPorts(cfg *container.Config, host *container.HostConfig) []types.ServicePortConfig {
	ports := []types.ServicePortConfig{}
	for target, bindings := range host.PortBindings {
		for _, binding := range bindings {
			port := types.ServicePortConfig{Target: uint32(target.Num()), Protocol: string(target.Proto()), Published: binding.HostPort}
			if binding.HostIP.IsValid() {
				port.HostIP = binding.HostIP.String()
			}
			ports = append(ports, port)
		}
	}
	if host.PublishAllPorts {
		for target := range cfg.ExposedPorts {
			if _, ok := host.PortBindings[target]; !ok {
				ports = append(ports, types.ServicePortConfig{Target: uint32(target.Num()), Protocol: string(target.Proto())})
			}
		}
	}
	sort.Slice(ports, func(i, j int) bool {
		a, b := ports[i], ports[j]
		if a.Target != b.Target {
			return a.Target < b.Target
		}
		return a.Protocol+a.HostIP+a.Published < b.Protocol+b.HostIP+b.Published
	})
	return ports
}

// convertedStoreInfo is what the Apps page shows: the title, the icon and the
// address behind Open. Apps from before Compose keep these in labels.
func convertedStoreInfo(name string, info container.InspectResponse, ports []types.ServicePortConfig) codegen.ComposeAppStoreInfo {
	labels := info.Config.Labels
	webPort := labels["web"]
	if webPort == "" {
		if web, ok := lo.Find(ports, func(p types.ServicePortConfig) bool { return p.Protocol == "tcp" && p.Published != "" }); ok {
			webPort = web.Published
		}
	}
	scheme := codegen.Scheme("http")
	if labels["protocol"] == "https" {
		scheme = "https"
	}
	storeInfo := codegen.ComposeAppStoreInfo{
		Author:      "CasaOS User",
		Category:    "unknown",
		Developer:   "unknown",
		Description: map[string]string{common.DefaultLanguage: labels["desc"]},
		Icon:        v1.AppIcon(&info),
		Index:       labels["index"],
		Main:        &name,
		PortMap:     webPort,
		Scheme:      &scheme,
		Tagline:     map[string]string{common.DefaultLanguage: "Converted from a single container"},
		Title:       map[string]string{common.DefaultLanguage: v1.AppName(&info)},
	}
	if labels["host"] != "" {
		storeInfo.Hostname = lo.ToPtr(labels["host"])
	}
	return storeInfo
}

// ConvertContainer turns a single container into a Compose app and returns the
// app's name. It returns once the app runs, or after putting everything back.
// A container that was stopped becomes an app that is not started.
func (s *ComposeService) ConvertContainer(ctx context.Context, id string) (string, error) {
	composeBackend, docker, err := apiService()
	if err != nil {
		return "", err
	}
	defer docker.Close()

	inspected, err := docker.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return "", err
	}
	info := inspected.Container
	// Without its image, the container's own settings can't be told from
	// inherited ones, and all of them are kept.
	img, err := docker.ImageInspect(ctx, info.Image)
	if err != nil {
		logger.Info("the image of a container to convert was not found", zap.Error(err), zap.String("container", info.Name))
	}

	project, err := ComposeAppFromContainer(info, img.InspectResponse)
	if err != nil {
		return "", err
	}
	name := project.Name

	if _, loaded := s.installationInProgress.LoadOrStore(name, true); loaded {
		return "", ErrComposeAppInstalling
	}
	defer s.installationInProgress.Delete(name)

	workingDirectory := filepath.Join(config.AppInfo.AppsPath, name)
	if _, err := os.Stat(workingDirectory); !errors.Is(err, os.ErrNotExist) {
		return "", notConvertible("there is already an app named " + name)
	}
	stacks, err := composeBackend.List(ctx, api.ListOptions{All: true})
	if err != nil {
		return "", err
	}
	if lo.ContainsBy(stacks, func(stack api.Stack) bool { return stack.ID == name }) {
		return "", notConvertible("there is already an app named " + name)
	}

	buf, err := yaml.Marshal(project)
	if err != nil {
		return "", err
	}
	// The values come from a running container: none of them is a variable.
	buf = bytes.ReplaceAll(buf, []byte("$"), []byte("$$"))

	if _, err := s.PrepareWorkingDirectory(name); err != nil {
		return "", err
	}
	composeFile := filepath.Join(workingDirectory, common.ComposeYAMLFileName)
	if err := os.WriteFile(composeFile, buf, 0o600); err != nil {
		cleanup(workingDirectory)
		return "", err
	}
	// Anything wrong with the file shows here, before the container is touched.
	app, err := LoadComposeAppFromConfigFile(name, composeFile)
	if err != nil {
		cleanup(workingDirectory)
		return "", err
	}

	if err := replaceWithApp(ctx, composeBackend, docker, info, app); err != nil {
		cleanup(workingDirectory)
		return "", err
	}
	return name, nil
}

func replaceWithApp(ctx context.Context, composeBackend api.Compose, docker client.APIClient, info container.InspectResponse, app *ComposeApp) (err error) {
	containerName := strings.TrimPrefix(info.Name, "/")
	wasRunning := info.State != nil && info.State.Running

	defer func() {
		if err == nil {
			return
		}
		// ctx may be the reason for the failure.
		undoCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), convertRollbackTime)
		defer cancel()
		if undoErr := restoreContainer(undoCtx, composeBackend, docker, info, app, wasRunning); undoErr != nil {
			logger.Error("failed to put a container back after a failed conversion", zap.Error(undoErr), zap.String("container", containerName))
			err = fmt.Errorf("%w. The old container could not be put back: %w", err, undoErr)
		}
	}()

	if wasRunning {
		if _, err := docker.ContainerStop(ctx, info.ID, client.ContainerStopOptions{}); err != nil {
			return err
		}
	}
	// With its old policy Docker could start it at the next boot, beside the
	// app and on the same data.
	if _, err := docker.ContainerUpdate(ctx, info.ID, client.ContainerUpdateOptions{
		RestartPolicy: &container.RestartPolicy{Name: container.RestartPolicyDisabled},
	}); err != nil {
		return err
	}
	oldName, err := freeContainerName(ctx, docker, containerName+oldContainerSuffix)
	if err != nil {
		return err
	}
	if _, err := docker.ContainerRename(ctx, info.ID, client.ContainerRenameOptions{NewName: oldName}); err != nil {
		return err
	}

	if err := app.Create(ctx, api.CreateOptions{}, composeBackend); err != nil {
		return err
	}
	if !wasRunning {
		return nil
	}
	if err := composeBackend.Start(ctx, app.Name, api.StartOptions{Project: (*codegen.ComposeApp)(app)}); err != nil {
		return err
	}
	return staysUp(ctx, docker, containerName)
}

// staysUp catches an app that starts and stops again at once.
func staysUp(ctx context.Context, docker client.APIClient, containerName string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(convertSettleTime):
	}
	result, err := docker.ContainerInspect(ctx, containerName, client.ContainerInspectOptions{})
	if err != nil {
		return err
	}
	if state := result.Container.State; state == nil || !state.Running || state.Restarting || result.Container.RestartCount > 0 {
		return fmt.Errorf("the app %s stopped right after it started", containerName)
	}
	return nil
}

// restoreContainer undoes every step of replaceWithApp that was done.
func restoreContainer(ctx context.Context, composeBackend api.Compose, docker client.APIClient, info container.InspectResponse, app *ComposeApp, wasRunning bool) error {
	// Neither volumes nor images: they belong to the old container.
	if err := composeBackend.Down(ctx, app.Name, api.DownOptions{Project: (*codegen.ComposeApp)(app)}); err != nil {
		return err
	}
	current, err := docker.ContainerInspect(ctx, info.ID, client.ContainerInspectOptions{})
	if err != nil {
		return err
	}
	if current.Container.Name != info.Name {
		if _, err := docker.ContainerRename(ctx, info.ID, client.ContainerRenameOptions{NewName: strings.TrimPrefix(info.Name, "/")}); err != nil {
			return err
		}
	}
	policy := info.HostConfig.RestartPolicy
	if _, err := docker.ContainerUpdate(ctx, info.ID, client.ContainerUpdateOptions{RestartPolicy: &policy}); err != nil {
		return err
	}
	if wasRunning {
		if _, err := docker.ContainerStart(ctx, info.ID, client.ContainerStartOptions{}); err != nil {
			return err
		}
	}
	return nil
}

func freeContainerName(ctx context.Context, docker client.APIClient, wanted string) (string, error) {
	containers, err := docker.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return "", err
	}
	used := map[string]bool{}
	for _, c := range containers.Items {
		for _, name := range c.Names {
			used[strings.TrimPrefix(name, "/")] = true
		}
	}
	name := wanted
	for i := 2; used[name]; i++ {
		name = fmt.Sprintf("%s%d", wanted, i)
	}
	return name, nil
}
