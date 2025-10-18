# Colima Monitor

An htop-style monitoring tool for Docker containers running in Colima.

![License](https://img.shields.io/badge/license-MIT-blue.svg)
![Go Version](https://img.shields.io/badge/go-1.21+-00ADD8.svg)

## Features

- **Real-time monitoring** of ALL containers (running and stopped)
- **CPU and Memory** usage statistics with color-coded indicators
- **Network I/O** (RX/TX) tracking
- **Block I/O** (Read/Write) monitoring
- **Process count** (PIDs) display
- **Interactive sorting** by CPU, memory, name, or status
- **Auto-detection** of Colima socket location
- **Keyboard controls** for easy navigation
- Updates every 2 seconds (pauseable)

## Installation

### From Source

```bash
git clone https://github.com/orchard9/colima-monitor.git
cd colima-monitor
make build
make install
```

### Using Go Install

```bash
go install github.com/orchard9/colima-monitor@latest
```

### Manual Build

```bash
go mod download
go build -o colima-monitor
```

## Usage

Simply run:

```bash
colima-monitor
```

The tool automatically detects your Docker socket in this order:
1. `DOCKER_HOST` environment variable
2. Colima socket at `~/.colima/default/docker.sock`
3. Standard Docker socket at `/var/run/docker.sock`

## Keyboard Controls

- `q` or `Ctrl+C` - Quit the application
- `c` - Sort by CPU usage
- `m` - Sort by Memory usage
- `n` - Sort by Name
- `s` - Sort by Status
- `p` - Pause/Resume updates
- `r` - Reset and refresh data

Each sort key toggles between ascending/descending order.

## Display

The monitor shows a table with the following columns:

- **CONTAINER ID** - Short container ID
- **NAME** - Container name
- **IMAGE** - Docker image name
- **STATUS** - Detailed status message
- **STATE** - Current state (running, exited, etc.)
- **CPU %** - CPU usage percentage (color-coded)
- **MEM USAGE** - Memory usage in bytes/KB/MB/GB
- **MEM %** - Memory usage percentage (color-coded)
- **NET I/O** - Network RX / TX bytes
- **BLOCK I/O** - Disk Read / Write bytes
- **PIDS** - Number of processes

## Color Coding

### State Colors
- 🟢 Green - Running
- 🔴 Red - Exited
- 🟡 Yellow - Paused
- 🟠 Orange - Restarting
- 🔴 Dark Red - Dead

### Resource Colors (CPU & Memory)
- 🟢 Green - < 20%
- 🟡 Yellow - 20-49%
- 🟠 Orange - 50-79%
- 🔴 Red - ≥ 80%

## Requirements

- Go 1.21+ (for building from source)
- Docker or Colima running
- Access to Docker socket

## How It Works

The monitor fetches container information and statistics from the Docker API every 2 seconds. For running containers, it collects real-time CPU, memory, network, and disk I/O metrics. Stopped containers are displayed without resource usage stats.

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## License

MIT License - see LICENSE file for details

## Author

Created for monitoring Docker containers running in Colima.
