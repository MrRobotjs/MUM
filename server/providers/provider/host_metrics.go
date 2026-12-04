package provider

import "time"

// Host metrics: a media server's own record of the machine it runs on, read
// on demand and never stored. Optional readings are nil when the server
// doesn't report them.

// HostSample is one moment: CPU as a percentage of the whole host, memory in
// bytes, network in bytes per second.
type HostSample struct {
	At                                time.Time
	CPUTotal, CPUServer, CPUTranscode float64
	CPUPreview, CPUSkips, GPU         *float64
	MemUsed, MemTotal, MemServer      int64
	NetRx, NetTx                      int64
	Sessions, Transcodes              int
}

// HostDisk is one drive the server stores media or data on.
type HostDisk struct {
	Label, Filesystem      string
	Categories             []string
	Total, Used, Available int64
	BytesPerDay            *float64
	DaysUntilFull          *float64
}

// HostInfo describes the machine and the server process.
type HostInfo struct {
	OS, Arch, Deployment, Version string
	Cores                         int
	PhysicalCores                 *int
	RAM, UptimeSeconds            int64
}

// HostAcceleration is the server's hardware transcoding state.
type HostAcceleration struct {
	Mode                      string
	Backend                   *string
	SessionCap, SessionsInUse int
	Devices, Encoders         []string
}

// HostMetrics is the server's current host state and its samples for a period.
type HostMetrics struct {
	Host         HostInfo
	Disks        []HostDisk
	Acceleration HostAcceleration
	Samples      []HostSample
	Resolution   int // seconds between samples
}
