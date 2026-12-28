package ports

import (
	"context"
	"net/netip"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

var dockerPortRe = regexp.MustCompile(`(?:(\[?[0-9a-fA-F:\.]+\]?):)?(\d+)(?:-\d+)?->\d+(?:-\d+)?/(tcp|udp)`)

// ContainerBinding associates a published host address, port, and protocol with a container.
type ContainerBinding struct {
	HostIP    string
	HostPort  int
	Protocol  model.Protocol
	Container *model.ContainerInfo
}

// ContainerPortMap maps "proto:hostPort" -> all published ContainerBindings on that port.
type ContainerPortMap map[string][]ContainerBinding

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
			ID:      strings.TrimSpace(cols[0]),
			Name:    strings.TrimSpace(cols[1]),
			Image:   strings.TrimSpace(cols[2]),
			Status:  strings.TrimSpace(cols[3]),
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
			p, err := strconv.Atoi(m[2])
			if err != nil || p <= 0 || p > 65535 {
				continue
			}
			hostIP := normalizeHostAddr(m[1])
			proto := model.Protocol(strings.ToLower(m[3]))
			key := string(proto) + ":" + strconv.Itoa(p)
			result[key] = append(result[key], ContainerBinding{
				HostIP:    hostIP,
				HostPort:  p,
				Protocol:  proto,
				Container: info,
			})
		}
	}
	return result
}

// Resolve finds the container matching (proto, addr, port), distinguishing wildcards
// and reporting ambiguity when more than one distinct container can own the socket.
func (m ContainerPortMap) Resolve(proto model.Protocol, addr string, port int) (match *model.ContainerInfo, ambiguous bool, candidates []*model.ContainerInfo) {
	if len(m) == 0 {
		return nil, false, nil
	}
	bindings := m[string(proto)+":"+strconv.Itoa(port)]
	if len(bindings) == 0 {
		return nil, false, nil
	}

	socketAddr := normalizeHostAddr(addr)
	socketWild := isWildcardAddr(socketAddr)

	exactSeen := make(map[string]*model.ContainerInfo)
	wildSeen := make(map[string]*model.ContainerInfo)
	for _, b := range bindings {
		if b.Container == nil {
			continue
		}
		bAddr := normalizeHostAddr(b.HostIP)
		bWild := isWildcardAddr(bAddr)
		id := containerIdentity(b.Container)

		if socketWild {
			if bWild && addressesOverlap(socketAddr, bAddr) {
				wildSeen[id] = b.Container
			}
			continue
		}
		if bAddr == socketAddr {
			exactSeen[id] = b.Container
		} else if bWild && addressesOverlap(socketAddr, bAddr) {
			wildSeen[id] = b.Container
		}
	}

	if socketWild {
		return pickContainer(wildSeen)
	}
	if len(exactSeen) > 0 {
		combined := make(map[string]*model.ContainerInfo, len(exactSeen)+len(wildSeen))
		for id, c := range exactSeen {
			combined[id] = c
		}
		for id, c := range wildSeen {
			combined[id] = c
		}
		if len(exactSeen) == 1 && len(combined) == 1 {
			return pickContainer(exactSeen)
		}
		return pickContainer(combined)
	}
	return pickContainer(wildSeen)
}

func pickContainer(byID map[string]*model.ContainerInfo) (*model.ContainerInfo, bool, []*model.ContainerInfo) {
	if len(byID) == 0 {
		return nil, false, nil
	}
	list := make([]*model.ContainerInfo, 0, len(byID))
	for _, c := range byID {
		list = append(list, c)
	}
	if len(list) == 1 {
		return list[0], false, nil
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Name != list[j].Name {
			return list[i].Name < list[j].Name
		}
		return list[i].ID < list[j].ID
	})
	return nil, true, list
}

func containerIdentity(c *model.ContainerInfo) string {
	if c == nil {
		return ""
	}
	if c.ID != "" {
		return c.Runtime + ":" + c.ID
	}
	return c.Runtime + ":name:" + c.Name
}

func normalizeHostAddr(addr string) string {
	s := strings.TrimSpace(addr)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if zone := strings.Index(s, "%"); zone != -1 {
		s = s[:zone]
	}
	if s == "" || s == "*" {
		return "*"
	}
	if parsed, err := netip.ParseAddr(s); err == nil {
		return parsed.Unmap().String()
	}
	return strings.ToLower(s)
}

func isWildcardAddr(norm string) bool {
	return norm == "*" || norm == "0.0.0.0" || norm == "::" || norm == ""
}

// SameSocket reports whether two entries represent the same listening socket (protocol, port, normalized address).
func SameSocket(a, b model.PortEntry) bool {
	return a.Protocol == b.Protocol && a.Port == b.Port && normalizeHostAddr(a.Address) == normalizeHostAddr(b.Address)
}

func addressesOverlap(a, b string) bool {
	na := normalizeHostAddr(a)
	nb := normalizeHostAddr(b)
	if na == nb {
		return true
	}
	if na == "*" || nb == "*" {
		return true
	}
	if na == "::" || nb == "::" {
		// On Linux dual-stack sockets, :: can overlap both IPv6 and IPv4 listeners.
		return true
	}
	if na == "0.0.0.0" {
		if parsed, err := netip.ParseAddr(nb); err == nil {
			return parsed.Is4()
		}
	}
	if nb == "0.0.0.0" {
		if parsed, err := netip.ParseAddr(na); err == nil {
			return parsed.Is4()
		}
	}
	return false
}

// FetchDockerPorts queries running Docker and Podman containers safely with a short timeout per runtime.
func FetchDockerPorts(ctx context.Context) ContainerPortMap {
	format := "{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}\t{{.Label \"com.docker.compose.project\"}}\t{{.Label \"com.docker.compose.service\"}}"
	combined := make(ContainerPortMap)
	for _, runtime := range []string{"docker", "podman"} {
		path, err := exec.LookPath(runtime)
		if err != nil {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		cmd := exec.CommandContext(cctx, path, "ps", "--format", format)
		out, runErr := cmd.Output()
		cancel()
		if runErr != nil {
			continue
		}
		for key, bindings := range ParseDockerPS(string(out), runtime) {
			combined[key] = append(combined[key], bindings...)
		}
	}
	if len(combined) == 0 {
		return nil
	}
	return combined
}
