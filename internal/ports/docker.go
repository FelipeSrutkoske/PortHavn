package ports

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gatewatch/internal/model"
)

var dockerPortRe = regexp.MustCompile(`(?:[0-9a-fA-F:\[\]\.]+:)?(\d+)(?:-\d+)?->\d+/(tcp|udp)`)

// ContainerPortMap maps "proto:hostPort" -> ContainerInfo.
type ContainerPortMap map[string]*model.ContainerInfo

// ParseDockerPS parses tab-separated output from:
// `docker ps --format "{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}\t{{.Label \"com.docker.compose.project\"}}\t{{.Label \"com.docker.compose.service\"}}"`
func ParseDockerPS(output string, runtime string) ContainerPortMap {
	result := make(ContainerPortMap)
	if runtime == "" {
		runtime = "docker"
	}
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 5 {
			continue
		}
		info := &model.ContainerInfo{
			ID:      cols[0],
			Name:    cols[1],
			Image:   cols[2],
			Status:  cols[3],
			Runtime: runtime,
		}
		if len(cols) >= 6 {
			info.Project = strings.TrimSpace(cols[5])
		}
		if len(cols) >= 7 {
			info.Service = strings.TrimSpace(cols[6])
		}
		portsBlob := cols[4]
		matches := dockerPortRe.FindAllStringSubmatch(portsBlob, -1)
		for _, m := range matches {
			p, err := strconv.Atoi(m[1])
			if err != nil || p <= 0 {
				continue
			}
			proto := strings.ToLower(m[2])
			key := proto + ":" + strconv.Itoa(p)
			result[key] = info
		}
	}
	return result
}

// FetchDockerPorts queries running Docker (or Podman) containers safely with a short timeout.
func FetchDockerPorts(ctx context.Context) ContainerPortMap {
	if _, err := exec.LookPath("docker"); err != nil {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	format := "{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}\t{{.Label \"com.docker.compose.project\"}}\t{{.Label \"com.docker.compose.service\"}}"
	cmd := exec.CommandContext(cctx, "docker", "ps", "--format", format)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return ParseDockerPS(string(out), "docker")
}
