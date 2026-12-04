package tofa

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"app/server/providers/provider"
)

// Host metrics from Tofa's own monitoring: the current host state, its
// sampled history for a period (Tofa keeps 2-second samples for an hour,
// minute samples for a day and 5-minute samples for about two weeks), and its
// hardware transcoding devices.

type metricSample struct {
	T            int64    `json:"t"`
	CPUTotal     float64  `json:"cpu_total"`
	CPUTofa      float64  `json:"cpu_tofa"`
	CPUTranscode float64  `json:"cpu_transcode"`
	CPUQuickview *float64 `json:"cpu_quickview"`
	CPUFillview  *float64 `json:"cpu_fillview"`
	CPUSkips     *float64 `json:"cpu_skips"`
	GPU          *float64 `json:"gpu_util"`
	MemUsed      int64    `json:"mem_used"`
	MemTotal     int64    `json:"mem_total"`
	MemTofa      int64    `json:"mem_tofa"`
	NetRx        int64    `json:"net_rx"`
	NetTx        int64    `json:"net_tx"`
	Sessions     int      `json:"sessions"`
	Transcodes   int      `json:"transcodes"`
}

type metricsSnapshot struct {
	Host struct {
		Arch          string `json:"arch"`
		Cores         int    `json:"cores"`
		PhysicalCores *int   `json:"physical_cores"`
		Deployment    string `json:"deployment"`
		OS            string `json:"os"`
		Version       string `json:"server_version"`
		RAM           int64  `json:"total_ram"`
		Uptime        int64  `json:"uptime_secs"`
	} `json:"host"`
	Disks []struct {
		Key        string   `json:"key"`
		MountPoint string   `json:"mount_point"`
		Filesystem string   `json:"filesystem"`
		Categories []string `json:"categories"`
		Total      int64    `json:"total"`
		Used       int64    `json:"used"`
		Available  int64    `json:"available"`
		Projection *struct {
			BytesPerDay   *float64 `json:"bytes_per_day"`
			DaysUntilFull *float64 `json:"days_until_full"`
		} `json:"projection"`
	} `json:"disks"`
	HwAccel struct {
		Backend       *string `json:"active_backend"`
		Mode          string  `json:"mode"`
		SessionCap    int     `json:"session_cap"`
		SessionsInUse int     `json:"sessions_in_use"`
	} `json:"hwaccel"`
}

type hwAccelStatus struct {
	Devices []struct {
		Kind string  `json:"kind"`
		Name *string `json:"name"`
	} `json:"devices"`
	Encoders []struct {
		Output  string `json:"output"`
		Encoder string `json:"encoder"`
		Enabled bool   `json:"enabled"`
	} `json:"encoders_in_use"`
}

// HostMetrics reads the host's current state and its samples between from
// and to.
func (s *Server) HostMetrics(ctx context.Context, from, to time.Time) (provider.HostMetrics, error) {
	var out provider.HostMetrics
	var snapshot metricsSnapshot
	if err := s.get(ctx, "/api/v1/system/metrics", &snapshot); err != nil {
		return out, err
	}
	var history struct {
		Resolution int            `json:"resolution_secs"`
		Samples    []metricSample `json:"samples"`
	}
	query := url.Values{"from": {fmt.Sprint(from.UnixMilli())}, "to": {fmt.Sprint(to.UnixMilli())}}
	if err := s.get(ctx, "/api/v1/system/metrics/history?"+query.Encode(), &history); err != nil {
		return out, err
	}
	var accel hwAccelStatus
	if err := s.get(ctx, "/api/v1/system/hwaccel", &accel); err != nil {
		return out, err
	}

	h := snapshot.Host
	out.Host = provider.HostInfo{OS: h.OS, Arch: h.Arch, Deployment: h.Deployment, Version: h.Version, Cores: h.Cores, PhysicalCores: h.PhysicalCores, RAM: h.RAM, UptimeSeconds: h.Uptime}
	for i, d := range snapshot.Disks {
		disk := provider.HostDisk{Label: diskLabel(i, d.MountPoint, d.Key, d.Filesystem, d.Categories), Filesystem: d.Filesystem, Categories: d.Categories, Total: d.Total, Used: d.Used, Available: d.Available}
		if d.Projection != nil {
			disk.BytesPerDay, disk.DaysUntilFull = d.Projection.BytesPerDay, d.Projection.DaysUntilFull
		}
		out.Disks = append(out.Disks, disk)
	}
	a := snapshot.HwAccel
	out.Acceleration = provider.HostAcceleration{Mode: a.Mode, Backend: a.Backend, SessionCap: a.SessionCap, SessionsInUse: a.SessionsInUse}
	for _, d := range accel.Devices {
		name := d.Kind
		if d.Name != nil && *d.Name != "" {
			name = *d.Name
		}
		out.Acceleration.Devices = append(out.Acceleration.Devices, name)
	}
	// Each enabled encoder as "output (encoder)", once.
	for _, e := range accel.Encoders {
		name := e.Encoder
		if e.Output != "" {
			name = e.Output + " (" + e.Encoder + ")"
		}
		if e.Enabled && !slices.Contains(out.Acceleration.Encoders, name) {
			out.Acceleration.Encoders = append(out.Acceleration.Encoders, name)
		}
	}
	out.Resolution = history.Resolution
	for _, m := range history.Samples {
		out.Samples = append(out.Samples, provider.HostSample{
			At: time.UnixMilli(m.T).UTC(), CPUTotal: m.CPUTotal, CPUServer: m.CPUTofa, CPUTranscode: m.CPUTranscode,
			CPUPreview: previewCPU(m.CPUQuickview, m.CPUFillview), CPUSkips: m.CPUSkips, GPU: m.GPU,
			MemUsed: m.MemUsed, MemTotal: m.MemTotal, MemServer: m.MemTofa, NetRx: m.NetRx, NetTx: m.NetTx,
			Sessions: m.Sessions, Transcodes: m.Transcodes,
		})
	}
	return out, nil
}

// previewCPU joins the two preview generators (quickview and fillview), or is
// nil when Tofa reports neither.
func previewCPU(quickview, fillview *float64) *float64 {
	if quickview == nil && fillview == nil {
		return nil
	}
	total := 0.0
	for _, v := range []*float64{quickview, fillview} {
		if v != nil {
			total += *v
		}
	}
	return &total
}

// diskLabel names a disk by its mount point or key, else by its position,
// filesystem and what Tofa keeps on it.
func diskLabel(index int, mount, key, filesystem string, categories []string) string {
	if mount != "" {
		return mount
	}
	if key != "" {
		return key
	}
	parts := []string{fmt.Sprintf("Disk %d", index+1)}
	if filesystem != "" {
		parts = append(parts, filesystem)
	}
	if len(categories) > 0 {
		parts = append(parts, strings.Join(categories, ", "))
	}
	return strings.Join(parts, " · ")
}
