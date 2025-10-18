package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"encoding/json"
	"io"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type ContainerStats struct {
	ID            string
	Name          string
	Image         string
	Status        string
	State         string
	CPUPercent    float64
	MemoryUsage   uint64
	MemoryLimit   uint64
	MemoryPercent float64
	NetRx         uint64
	NetTx         uint64
	BlockRead     uint64
	BlockWrite    uint64
	PIDs          uint64
}

type Monitor struct {
	cli        *client.Client
	app        *tview.Application
	table      *tview.Table
	statusBar  *tview.TextView
	containers map[string]*ContainerStats
	sortBy     string
	sortAsc    bool
	paused     bool
}

func getDockerHost() string {
	// Check for DOCKER_HOST env var first
	if host := os.Getenv("DOCKER_HOST"); host != "" {
		return host
	}

	// Try Colima socket
	homeDir, err := os.UserHomeDir()
	if err == nil {
		colimaSocket := homeDir + "/.colima/default/docker.sock"
		if _, err := os.Stat(colimaSocket); err == nil {
			return "unix://" + colimaSocket
		}
	}

	// Fallback to standard Docker socket
	return "unix:///var/run/docker.sock"
}

func NewMonitor() (*Monitor, error) {
	dockerHost := getDockerHost()

	cli, err := client.NewClientWithOpts(
		client.WithHost(dockerHost),
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create Docker client (host: %s): %w", dockerHost, err)
	}

	m := &Monitor{
		cli:        cli,
		containers: make(map[string]*ContainerStats),
		sortBy:     "cpu",
		sortAsc:    false,
		paused:     false,
	}

	return m, nil
}

func (m *Monitor) setupUI() {
	m.app = tview.NewApplication()
	m.table = tview.NewTable().
		SetBorders(false).
		SetSelectable(false, false).
		SetFixed(1, 0)

	m.statusBar = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignLeft)

	// Main layout
	flex := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(m.table, 0, 1, true).
		AddItem(m.statusBar, 1, 0, false)

	m.app.SetRoot(flex, true)

	// Set up key bindings
	m.app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEsc, tcell.KeyCtrlC:
			m.app.Stop()
			return nil
		case tcell.KeyRune:
			switch event.Rune() {
			case 'q', 'Q':
				m.app.Stop()
				return nil
			case 'c', 'C':
				m.sortBy = "cpu"
				m.sortAsc = !m.sortAsc
			case 'm', 'M':
				m.sortBy = "memory"
				m.sortAsc = !m.sortAsc
			case 'n', 'N':
				m.sortBy = "name"
				m.sortAsc = !m.sortAsc
			case 's', 'S':
				m.sortBy = "status"
				m.sortAsc = !m.sortAsc
			case 'p', 'P':
				m.paused = !m.paused
			case 'r', 'R':
				m.containers = make(map[string]*ContainerStats)
			}
		}
		return event
	})
}

func (m *Monitor) updateStatusBar() {
	running := 0
	stopped := 0
	total := 0

	for _, c := range m.containers {
		total++
		if c.State == "running" {
			running++
		} else {
			stopped++
		}
	}

	sortIndicator := "↓"
	if m.sortAsc {
		sortIndicator = "↑"
	}

	pausedText := ""
	if m.paused {
		pausedText = " [yellow](PAUSED)[white]"
	}

	status := fmt.Sprintf(
		"[green]Containers:[white] %d total | [green]%d[white] running | [red]%d[white] stopped | "+
			"[blue]Sort:[white] %s %s | [yellow]q[white]:quit [yellow]c[white]:cpu [yellow]m[white]:mem "+
			"[yellow]n[white]:name [yellow]s[white]:status [yellow]p[white]:pause [yellow]r[white]:reset%s",
		total, running, stopped, m.sortBy, sortIndicator, pausedText,
	)

	m.statusBar.SetText(status)
}

func (m *Monitor) fetchContainers(ctx context.Context) error {
	containers, err := m.cli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return fmt.Errorf("failed to list containers: %w", err)
	}

	newContainers := make(map[string]*ContainerStats)

	for _, c := range containers {
		stats := &ContainerStats{
			ID:     c.ID[:12],
			Name:   strings.TrimPrefix(c.Names[0], "/"),
			Image:  c.Image,
			Status: c.Status,
			State:  c.State,
		}

		// Only get stats for running containers
		if c.State == "running" {
			statsResp, err := m.cli.ContainerStats(ctx, c.ID, false)
			if err == nil {
				defer statsResp.Body.Close()
				var v types.StatsJSON
				body, err := io.ReadAll(statsResp.Body)
				if err == nil && json.Unmarshal(body, &v) == nil {
					stats.CPUPercent = calculateCPUPercent(&v)
					stats.MemoryUsage = v.MemoryStats.Usage
					stats.MemoryLimit = v.MemoryStats.Limit
					stats.MemoryPercent = float64(v.MemoryStats.Usage) / float64(v.MemoryStats.Limit) * 100.0

					// Network stats
					for _, netStats := range v.Networks {
						stats.NetRx += netStats.RxBytes
						stats.NetTx += netStats.TxBytes
					}

					// Block IO stats
					if v.BlkioStats.IoServiceBytesRecursive != nil {
						for _, bio := range v.BlkioStats.IoServiceBytesRecursive {
							if bio.Op == "read" || bio.Op == "Read" {
								stats.BlockRead += bio.Value
							}
							if bio.Op == "write" || bio.Op == "Write" {
								stats.BlockWrite += bio.Value
							}
						}
					}

					stats.PIDs = v.PidsStats.Current
				}
			}
		}

		newContainers[c.ID] = stats
	}

	m.containers = newContainers
	return nil
}

func calculateCPUPercent(stats *types.StatsJSON) float64 {
	cpuDelta := float64(stats.CPUStats.CPUUsage.TotalUsage) - float64(stats.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(stats.CPUStats.SystemUsage) - float64(stats.PreCPUStats.SystemUsage)

	if systemDelta > 0.0 && cpuDelta > 0.0 {
		return (cpuDelta / systemDelta) * float64(len(stats.CPUStats.CPUUsage.PercpuUsage)) * 100.0
	}
	return 0.0
}

func (m *Monitor) sortContainers() []*ContainerStats {
	containers := make([]*ContainerStats, 0, len(m.containers))
	for _, c := range m.containers {
		containers = append(containers, c)
	}

	sort.Slice(containers, func(i, j int) bool {
		var less bool
		switch m.sortBy {
		case "cpu":
			less = containers[i].CPUPercent < containers[j].CPUPercent
		case "memory":
			less = containers[i].MemoryUsage < containers[j].MemoryUsage
		case "name":
			less = containers[i].Name < containers[j].Name
		case "status":
			less = containers[i].State < containers[j].State
		default:
			less = containers[i].CPUPercent < containers[j].CPUPercent
		}

		if m.sortAsc {
			return less
		}
		return !less
	})

	return containers
}

func (m *Monitor) updateTable() {
	m.table.Clear()

	// Header
	headers := []string{"CONTAINER ID", "NAME", "IMAGE", "STATUS", "STATE", "CPU %", "MEM USAGE", "MEM %", "NET I/O", "BLOCK I/O", "PIDS"}
	for col, header := range headers {
		cell := tview.NewTableCell(header).
			SetTextColor(tcell.ColorYellow).
			SetAlign(tview.AlignLeft).
			SetSelectable(false).
			SetExpansion(1)
		m.table.SetCell(0, col, cell)
	}

	// Data rows
	containers := m.sortContainers()
	for row, c := range containers {
		cells := []struct {
			text  string
			color tcell.Color
		}{
			{c.ID, tcell.ColorWhite},
			{c.Name, tcell.NewRGBColor(0, 255, 255)}, // Cyan
			{truncate(c.Image, 40), tcell.ColorGreen},
			{truncate(c.Status, 30), tcell.ColorWhite},
			{getStateDisplay(c.State), getStateColor(c.State)},
			{fmt.Sprintf("%.2f%%", c.CPUPercent), getCPUColor(c.CPUPercent)},
			{formatBytes(c.MemoryUsage), tcell.ColorWhite},
			{fmt.Sprintf("%.2f%%", c.MemoryPercent), getMemColor(c.MemoryPercent)},
			{fmt.Sprintf("%s / %s", formatBytes(c.NetRx), formatBytes(c.NetTx)), tcell.ColorBlue},
			{fmt.Sprintf("%s / %s", formatBytes(c.BlockRead), formatBytes(c.BlockWrite)), tcell.NewRGBColor(255, 0, 255)}, // Magenta
			{fmt.Sprintf("%d", c.PIDs), tcell.ColorWhite},
		}

		for col, cell := range cells {
			tableCell := tview.NewTableCell(cell.text).
				SetTextColor(cell.color).
				SetAlign(tview.AlignLeft).
				SetSelectable(false).
				SetExpansion(1)
			m.table.SetCell(row+1, col, tableCell)
		}
	}
}

func getStateDisplay(state string) string {
	switch state {
	case "running":
		return "▶ RUN"
	case "exited":
		return "■ EXIT"
	case "paused":
		return "⏸ PAUSE"
	case "restarting":
		return "⟳ REST"
	case "dead":
		return "✖ DEAD"
	default:
		return state
	}
}

func getStateColor(state string) tcell.Color {
	switch state {
	case "running":
		return tcell.ColorGreen
	case "exited":
		return tcell.ColorRed
	case "paused":
		return tcell.ColorYellow
	case "restarting":
		return tcell.ColorOrange
	case "dead":
		return tcell.ColorDarkRed
	default:
		return tcell.ColorWhite
	}
}

func getCPUColor(percent float64) tcell.Color {
	switch {
	case percent >= 80:
		return tcell.ColorRed
	case percent >= 50:
		return tcell.ColorOrange
	case percent >= 20:
		return tcell.ColorYellow
	default:
		return tcell.ColorGreen
	}
}

func getMemColor(percent float64) tcell.Color {
	switch {
	case percent >= 80:
		return tcell.ColorRed
	case percent >= 50:
		return tcell.ColorOrange
	case percent >= 20:
		return tcell.ColorYellow
	default:
		return tcell.ColorGreen
	}
}

func formatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func (m *Monitor) Run() error {
	m.setupUI()

	ctx := context.Background()

	// Initial fetch
	if err := m.fetchContainers(ctx); err != nil {
		return err
	}
	m.updateTable()
	m.updateStatusBar()

	// Start background updater
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			if !m.paused {
				if err := m.fetchContainers(ctx); err != nil {
					log.Printf("Error fetching containers: %v", err)
					continue
				}
				m.app.QueueUpdateDraw(func() {
					m.updateTable()
					m.updateStatusBar()
				})
			} else {
				m.app.QueueUpdateDraw(func() {
					m.updateStatusBar()
				})
			}
		}
	}()

	return m.app.Run()
}

func main() {
	monitor, err := NewMonitor()
	if err != nil {
		log.Fatalf("Failed to create monitor: %v", err)
		os.Exit(1)
	}

	if err := monitor.Run(); err != nil {
		log.Fatalf("Error running monitor: %v", err)
		os.Exit(1)
	}
}
