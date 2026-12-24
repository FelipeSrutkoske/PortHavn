package model

import "testing"

func TestExposureAndIsWildcardNormalized(t *testing.T) {
	cases := []struct {
		addr     string
		wildcard bool
		exposure string
	}{
		{"0.0.0.0", true, "rede"},
		{"::", true, "rede"},
		{"[::]", true, "rede"},
		{"*", true, "rede"},
		{"", true, "rede"},
		{"::ffff:0.0.0.0", true, "rede"},
		{"127.0.0.1", false, "local"},
		{"127.0.0.53", false, "local"},
		{"::1", false, "local"},
		{"[::1]", false, "local"},
		{"::ffff:127.0.0.1", false, "local"},
		{"[fe80::1%eth0]", false, "privado"},
		{"192.168.1.10", false, "privado"},
	}
	for _, tc := range cases {
		p := PortEntry{Address: tc.addr}
		if got := p.IsWildcard(); got != tc.wildcard {
			t.Errorf("IsWildcard(%q) = %v, want %v", tc.addr, got, tc.wildcard)
		}
		if got := p.Exposure(); got != tc.exposure {
			t.Errorf("Exposure(%q) = %q, want %q", tc.addr, got, tc.exposure)
		}
	}
}

func TestCategoryAndWhatLabel(t *testing.T) {
	dev := PortEntry{Category: CatDev, Service: "Vite", ProjectHint: "web"}
	if dev.CategoryLabel() != "dev" || dev.WhatLabel() != "Vite · web" {
		t.Fatalf("unexpected dev labels: cat=%q what=%q", dev.CategoryLabel(), dev.WhatLabel())
	}

	dk := PortEntry{Category: CatDocker, Service: "PostgreSQL", Container: &ContainerInfo{Name: "pg-main"}}
	if dk.CategoryLabel() != "docker" || dk.WhatLabel() != "pg-main · PostgreSQL" {
		t.Fatalf("unexpected docker labels: cat=%q what=%q", dk.CategoryLabel(), dk.WhatLabel())
	}

	amb := PortEntry{Category: CatSystem, Service: "HTTP Alt", ContainerAmbiguous: true}
	if amb.CategoryLabel() != "docker" || amb.WhatLabel() != "HTTP Alt · container ambíguo" {
		t.Fatalf("unexpected ambiguous labels: cat=%q what=%q", amb.CategoryLabel(), amb.WhatLabel())
	}

	unk := PortEntry{Category: CatSystem, Service: "SSH", Process: ProcessInfo{Unknown: true}}
	if unk.CategoryLabel() != "sys" || unk.WhatLabel() != "SSH (sistema)" {
		t.Fatalf("unexpected unknown labels: cat=%q what=%q", unk.CategoryLabel(), unk.WhatLabel())
	}

	plain := PortEntry{Category: CatSystem}
	if plain.WhatLabel() != "sistema (sem sudo)" {
		t.Fatalf("unexpected fallback label: %q", plain.WhatLabel())
	}
}

func TestURLByProtocolAndService(t *testing.T) {
	cases := []struct {
		entry PortEntry
		want  string
	}{
		{PortEntry{Port: 53, Protocol: ProtoUDP}, "udp://localhost:53"},
		{PortEntry{Port: 22, Protocol: ProtoTCP, Category: CatSystem}, "ssh://localhost:22"},
		{PortEntry{Port: 5432, Protocol: ProtoTCP, Category: CatInfra}, "postgres://localhost:5432"},
		{PortEntry{Port: 3306, Protocol: ProtoTCP, Category: CatInfra}, "mysql://localhost:3306"},
		{PortEntry{Port: 6379, Protocol: ProtoTCP, Category: CatInfra}, "redis://localhost:6379"},
		{PortEntry{Port: 27017, Protocol: ProtoTCP, Category: CatInfra}, "mongodb://localhost:27017"},
		{PortEntry{Port: 5672, Protocol: ProtoTCP, Category: CatInfra}, "amqp://localhost:5672"},
		{PortEntry{Port: 443, Protocol: ProtoTCP, Category: CatSystem}, "https://localhost:443"},
		{PortEntry{Port: 8443, Protocol: ProtoTCP, Category: CatDev}, "https://localhost:8443"},
		{PortEntry{Port: 9092, Protocol: ProtoTCP, Category: CatInfra}, "tcp://localhost:9092"},
		{PortEntry{Port: 9090, Protocol: ProtoTCP, Category: CatInfra}, "http://localhost:9090"},
		{PortEntry{Port: 3000, Protocol: ProtoTCP, Category: CatDev}, "http://localhost:3000"},
	}
	for _, tc := range cases {
		if got := tc.entry.URL(); got != tc.want {
			t.Errorf("URL(%+v) = %q, want %q", tc.entry, got, tc.want)
		}
	}
}

func TestMatchesQueryExtendedFields(t *testing.T) {
	e := PortEntry{
		Port:               8080,
		Protocol:           ProtoTCP,
		Address:            "0.0.0.0",
		Category:           CatDocker,
		Process:            ProcessInfo{PID: 1001, Name: "docker-proxy"},
		ExtraPIDs:          []int{1002},
		ContainerAmbiguous: true,
		ContainerCandidates: []*ContainerInfo{
			{ID: "deadbeef1234", Name: "api-canary", Image: "ghcr.io/org/api:v2"},
		},
	}

	for _, q := range []string{"1002", "deadbeef", "api-canary", "ghcr.io", "rede", "docker"} {
		if !e.MatchesQuery(q) {
			t.Errorf("expected MatchesQuery(%q) to return true", q)
		}
	}
	if e.MatchesQuery("postgres") {
		t.Error("expected MatchesQuery('postgres') to return false")
	}
}
