package main

// cloud.go — tiny OpenStack helper copy-pasted into the OpenStack days.
// Region discovery is borrowed from arnaudmorin/openstack-list-all-regions (ola):
// every region exposing a public compute endpoint is queried in parallel.
// Without credentials (or with --mock) a fake cloud is used instead.

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gophercloud/gophercloud/v2"
	"github.com/gophercloud/gophercloud/v2/openstack"
	"github.com/gophercloud/gophercloud/v2/openstack/compute/v2/flavors"
	"github.com/gophercloud/gophercloud/v2/openstack/compute/v2/keypairs"
	"github.com/gophercloud/gophercloud/v2/openstack/compute/v2/servers"
	"github.com/gophercloud/gophercloud/v2/openstack/identity/v3/tokens"
	"github.com/gophercloud/gophercloud/v2/openstack/image/v2/images"
	"github.com/gophercloud/gophercloud/v2/openstack/networking/v2/networks"
	"github.com/gophercloud/utils/v2/openstack/clientconfig"
)

const maxWorkers = 40

type Server struct {
	Region, ID, Name, Status string
	FlavorID, FlavorName     string
	VCPUs, RAM               int
	IPs                      []string
	Metadata                 map[string]string
	Created                  time.Time
}

type Flavor struct {
	ID, Name         string
	VCPUs, RAM, Disk int
}

type Image struct {
	ID, Name, Visibility, DiskFormat string
	SizeBytes                        int64
	MinDisk                          int
	Created                          time.Time
	Properties                       map[string]any
}

type Network struct{ ID, Name string }

type Cloud struct {
	Mock     bool
	Regions  []string
	provider *gophercloud.ProviderClient
	mu       sync.Mutex
	fake     []Server
}

// NewCloud authenticates like the openstack CLI (OS_CLOUD / OS_*), or falls back to a fake cloud.
func NewCloud(ctx context.Context, mock bool) (*Cloud, error) {
	if !mock && os.Getenv("OS_CLOUD") == "" && os.Getenv("OS_AUTH_URL") == "" {
		fmt.Fprintln(os.Stderr, "no OS_CLOUD / OS_AUTH_URL found: using the --mock cloud")
		mock = true
	}
	if mock {
		return newMock(), nil
	}
	provider, err := clientconfig.AuthenticatedClient(ctx, &clientconfig.ClientOpts{})
	if err != nil {
		return nil, fmt.Errorf("authentication failed: %w", err)
	}
	c := &Cloud{provider: provider}
	res, ok := provider.GetAuthResult().(tokens.CreateResult)
	if !ok {
		return nil, fmt.Errorf("only Keystone v3 authentication is supported")
	}
	catalog, err := res.ExtractServiceCatalog()
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, svc := range catalog.Entries {
		if svc.Type != "compute" {
			continue
		}
		for _, ep := range svc.Endpoints {
			if ep.Interface == "public" {
				set[ep.Region] = true
			}
		}
	}
	for r := range set {
		c.Regions = append(c.Regions, r)
	}
	sort.Strings(c.Regions)
	if len(c.Regions) == 0 {
		return nil, fmt.Errorf("no compute region in the catalog")
	}
	return c, nil
}

func (c *Cloud) eo(region string) gophercloud.EndpointOpts {
	return gophercloud.EndpointOpts{Region: region, Availability: gophercloud.AvailabilityPublic}
}

func (c *Cloud) compute(region string) (*gophercloud.ServiceClient, error) {
	return openstack.NewComputeV2(c.provider, c.eo(region))
}

// ForEachRegion runs fn on every region in parallel (max 40 at a time), ola style.
func (c *Cloud) ForEachRegion(fn func(region string) error) map[string]error {
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		sem  = make(chan struct{}, maxWorkers)
		errs = map[string]error{}
	)
	for _, region := range c.Regions {
		wg.Add(1)
		go func(region string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if err := fn(region); err != nil {
				mu.Lock()
				errs[region] = err
				mu.Unlock()
			}
		}(region)
	}
	wg.Wait()
	return errs
}

// AllServers lists the servers of every region; failing regions are returned in the error map.
func (c *Cloud) AllServers(ctx context.Context) ([]Server, map[string]error) {
	if c.Mock {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.mockTick()
		out := make([]Server, len(c.fake))
		copy(out, c.fake)
		return out, map[string]error{"WAW1": fmt.Errorf("mock: region on fire 🔥")}
	}
	var mu sync.Mutex
	var all []Server
	errs := c.ForEachRegion(func(region string) error {
		s, err := c.Servers(ctx, region)
		if err != nil {
			return err
		}
		mu.Lock()
		all = append(all, s...)
		mu.Unlock()
		return nil
	})
	sort.Slice(all, func(i, j int) bool {
		if all[i].Region != all[j].Region {
			return all[i].Region < all[j].Region
		}
		return all[i].Name < all[j].Name
	})
	return all, errs
}

func (c *Cloud) Servers(ctx context.Context, region string) ([]Server, error) {
	if c.Mock {
		all, _ := c.AllServers(ctx)
		var out []Server
		for _, s := range all {
			if s.Region == region {
				out = append(out, s)
			}
		}
		return out, nil
	}
	cl, err := c.compute(region)
	if err != nil {
		return nil, err
	}
	pages, err := servers.List(cl, servers.ListOpts{}).AllPages(ctx)
	if err != nil {
		return nil, err
	}
	list, err := servers.ExtractServers(pages)
	if err != nil {
		return nil, err
	}
	fl, _ := c.Flavors(ctx, region)
	byID := map[string]Flavor{}
	for _, f := range fl {
		byID[f.ID] = f
	}
	out := make([]Server, 0, len(list))
	for _, s := range list {
		fid, _ := s.Flavor["id"].(string)
		f := byID[fid]
		name := f.Name
		if n, ok := s.Flavor["original_name"].(string); ok {
			name = n
		}
		if v, ok := s.Flavor["vcpus"].(float64); ok {
			f.VCPUs = int(v)
		}
		if v, ok := s.Flavor["ram"].(float64); ok {
			f.RAM = int(v)
		}
		out = append(out, Server{
			Region: region, ID: s.ID, Name: s.Name, Status: s.Status,
			FlavorID: fid, FlavorName: name, VCPUs: f.VCPUs, RAM: f.RAM,
			IPs: extractIPs(s.Addresses), Metadata: s.Metadata, Created: s.Created,
		})
	}
	return out, nil
}

func extractIPs(addresses map[string]any) []string {
	var ips []string
	for _, v := range addresses {
		list, _ := v.([]any)
		for _, a := range list {
			addr, _ := a.(map[string]any)
			if ver, _ := addr["version"].(float64); ver == 4 {
				ip, _ := addr["addr"].(string)
				ips = append(ips, ip)
			}
		}
	}
	sort.Strings(ips)
	return ips
}

func (c *Cloud) Flavors(ctx context.Context, region string) ([]Flavor, error) {
	if c.Mock {
		return mockFlavors, nil
	}
	cl, err := c.compute(region)
	if err != nil {
		return nil, err
	}
	pages, err := flavors.ListDetail(cl, flavors.ListOpts{}).AllPages(ctx)
	if err != nil {
		return nil, err
	}
	list, err := flavors.ExtractFlavors(pages)
	if err != nil {
		return nil, err
	}
	out := make([]Flavor, 0, len(list))
	for _, f := range list {
		out = append(out, Flavor{ID: f.ID, Name: f.Name, VCPUs: f.VCPUs, RAM: f.RAM, Disk: f.Disk})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].VCPUs != out[j].VCPUs {
			return out[i].VCPUs < out[j].VCPUs
		}
		return out[i].RAM < out[j].RAM
	})
	return out, nil
}

func (c *Cloud) Images(ctx context.Context, region string) ([]Image, error) {
	if c.Mock {
		return mockImages, nil
	}
	cl, err := openstack.NewImageV2(c.provider, c.eo(region))
	if err != nil {
		return nil, err
	}
	pages, err := images.List(cl, images.ListOpts{Status: images.ImageStatusActive}).AllPages(ctx)
	if err != nil {
		return nil, err
	}
	list, err := images.ExtractImages(pages)
	if err != nil {
		return nil, err
	}
	out := make([]Image, 0, len(list))
	for _, i := range list {
		out = append(out, Image{ID: i.ID, Name: i.Name, Visibility: string(i.Visibility), DiskFormat: i.DiskFormat, SizeBytes: i.SizeBytes,
			MinDisk: i.MinDiskGigabytes, Created: i.CreatedAt, Properties: i.Properties})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (c *Cloud) Networks(ctx context.Context, region string) ([]Network, error) {
	if c.Mock {
		return []Network{{ID: "mock-net", Name: "Ext-Net"}}, nil
	}
	cl, err := openstack.NewNetworkV2(c.provider, c.eo(region))
	if err != nil {
		return nil, err
	}
	pages, err := networks.List(cl, networks.ListOpts{}).AllPages(ctx)
	if err != nil {
		return nil, err
	}
	list, err := networks.ExtractNetworks(pages)
	if err != nil {
		return nil, err
	}
	out := make([]Network, 0, len(list))
	for _, n := range list {
		out = append(out, Network{ID: n.ID, Name: n.Name})
	}
	return out, nil
}

// PickNetwork returns the network named want, else Ext-Net / public, else the first one.
func PickNetwork(nets []Network, want string) (Network, error) {
	if len(nets) == 0 {
		return Network{}, fmt.Errorf("no network available")
	}
	for _, pref := range []string{want, "Ext-Net", "public", "ext-net", "external"} {
		for _, n := range nets {
			if pref != "" && n.Name == pref {
				return n, nil
			}
		}
	}
	if want != "" {
		return Network{}, fmt.Errorf("network %q not found", want)
	}
	return nets[0], nil
}

type CreateReq struct {
	Region, Name, FlavorID, ImageID, NetworkID, KeyName string
	Metadata                                            map[string]string
}

func (c *Cloud) Create(ctx context.Context, r CreateReq) (string, error) {
	if c.Mock {
		c.mu.Lock()
		defer c.mu.Unlock()
		id := fmt.Sprintf("mock-%08x", rand.Uint32())
		f := mockFlavors[0]
		for _, x := range mockFlavors {
			if x.ID == r.FlavorID {
				f = x
			}
		}
		c.fake = append(c.fake, Server{Region: r.Region, ID: id, Name: r.Name, Status: "BUILD", FlavorID: f.ID,
			FlavorName: f.Name, VCPUs: f.VCPUs, RAM: f.RAM, Metadata: r.Metadata, Created: time.Now(),
			IPs: []string{fmt.Sprintf("203.0.113.%d", rand.Intn(250)+2)}})
		return id, nil
	}
	cl, err := c.compute(r.Region)
	if err != nil {
		return "", err
	}
	var opts servers.CreateOptsBuilder = servers.CreateOpts{
		Name: r.Name, FlavorRef: r.FlavorID, ImageRef: r.ImageID,
		Networks: []servers.Network{{UUID: r.NetworkID}}, Metadata: r.Metadata,
	}
	if r.KeyName != "" {
		opts = keypairs.CreateOptsExt{CreateOptsBuilder: opts, KeyName: r.KeyName}
	}
	s, err := servers.Create(ctx, cl, opts, nil).Extract()
	if err != nil {
		return "", err
	}
	return s.ID, nil
}

// Action runs reboot-soft, reboot-hard, start, stop or delete on a server.
func (c *Cloud) Action(ctx context.Context, region, id, action string) error {
	if c.Mock {
		c.mu.Lock()
		defer c.mu.Unlock()
		for i := range c.fake {
			if c.fake[i].ID != id {
				continue
			}
			switch action {
			case "reboot-soft", "reboot-hard":
				c.fake[i].Status = map[string]string{"reboot-soft": "REBOOT", "reboot-hard": "HARD_REBOOT"}[action]
			case "start":
				c.fake[i].Status = "ACTIVE"
			case "stop":
				c.fake[i].Status = "SHUTOFF"
			case "delete":
				c.fake = append(c.fake[:i], c.fake[i+1:]...)
			}
			return nil
		}
		return fmt.Errorf("mock: server %s not found", id)
	}
	cl, err := c.compute(region)
	if err != nil {
		return err
	}
	switch action {
	case "reboot-soft":
		return servers.Reboot(ctx, cl, id, servers.RebootOpts{Type: servers.SoftReboot}).ExtractErr()
	case "reboot-hard":
		return servers.Reboot(ctx, cl, id, servers.RebootOpts{Type: servers.HardReboot}).ExtractErr()
	case "start":
		return servers.Start(ctx, cl, id).ExtractErr()
	case "stop":
		return servers.Stop(ctx, cl, id).ExtractErr()
	case "delete":
		return servers.Delete(ctx, cl, id).ExtractErr()
	}
	return fmt.Errorf("unknown action %q", action)
}

// ---------------------------------------------------------------- mock cloud

var mockFlavors = []Flavor{
	{"f-d2-2", "d2-2", 1, 2048, 25}, {"f-d2-4", "d2-4", 2, 4096, 50}, {"f-d2-8", "d2-8", 4, 8192, 50},
	{"f-b3-8", "b3-8", 2, 8192, 50}, {"f-b3-16", "b3-16", 4, 16384, 100}, {"f-b3-32", "b3-32", 8, 32768, 200},
	{"f-c3-64", "c3-64", 32, 65536, 400}, {"f-t2-180", "t2-180", 60, 184320, 800}, {"f-hgr-512", "hgr.monster", 128, 524288, 2000},
}

var mockImages = []Image{
	{ID: "i-deb12", Name: "Debian 12", Visibility: "public", DiskFormat: "qcow2", SizeBytes: 380 << 20, MinDisk: 2, Created: time.Date(2023, 6, 10, 0, 0, 0, 0, time.UTC), Properties: map[string]any{"os_distro": "debian"}},
	{ID: "i-deb13", Name: "Debian 13", Visibility: "public", DiskFormat: "qcow2", SizeBytes: 410 << 20, MinDisk: 2, Created: time.Date(2025, 8, 9, 0, 0, 0, 0, time.UTC), Properties: map[string]any{"os_distro": "debian"}},
	{ID: "i-u2404", Name: "Ubuntu 24.04", Visibility: "public", DiskFormat: "qcow2", SizeBytes: 590 << 20, MinDisk: 3, Created: time.Date(2024, 4, 25, 0, 0, 0, 0, time.UTC), Properties: map[string]any{"os_distro": "ubuntu"}},
	{ID: "i-u1804", Name: "Ubuntu 18.04", Visibility: "public", DiskFormat: "qcow2", SizeBytes: 330 << 20, MinDisk: 2, Created: time.Date(2018, 4, 26, 0, 0, 0, 0, time.UTC), Properties: map[string]any{"os_distro": "ubuntu"}},
	{ID: "i-rocky9", Name: "Rocky Linux 9", Visibility: "public", DiskFormat: "qcow2", SizeBytes: 900 << 20, MinDisk: 10, Created: time.Date(2022, 7, 14, 0, 0, 0, 0, time.UTC), Properties: map[string]any{"os_distro": "rocky"}},
	{ID: "i-alpine", Name: "Alpine 3.20", Visibility: "public", DiskFormat: "raw", SizeBytes: 60 << 20, MinDisk: 1, Created: time.Date(2024, 5, 22, 0, 0, 0, 0, time.UTC), Properties: map[string]any{"os_distro": "alpine"}},
	{ID: "i-win", Name: "Windows Server 2022", Visibility: "public", DiskFormat: "qcow2", SizeBytes: 12 << 30, MinDisk: 50, Created: time.Date(2022, 9, 1, 0, 0, 0, 0, time.UTC), Properties: map[string]any{"os_distro": "windows"}},
	{ID: "i-snap", Name: "snapshot-avant-la-catastrophe", Visibility: "private", DiskFormat: "qcow2", SizeBytes: 3 << 30, MinDisk: 20, Created: time.Date(2026, 11, 13, 17, 0, 0, 0, time.UTC), Properties: map[string]any{"image_type": "snapshot"}},
}

func newMock() *Cloud {
	c := &Cloud{Mock: true, Regions: []string{"BHS5", "DE1", "GRA11", "SBG5", "UK1", "WAW1"}}
	names := []string{"web", "db", "cache", "worker", "bastion", "gitlab", "jenkins", "k8s-node", "minecraft", "prod-old", "test", "tmp-arnaud"}
	statuses := []string{"ACTIVE", "ACTIVE", "ACTIVE", "ACTIVE", "ACTIVE", "SHUTOFF", "ERROR", "BUILD"}
	r := rand.New(rand.NewSource(42))
	for _, region := range c.Regions {
		if region == "WAW1" {
			continue
		}
		for i := 0; i < 4+r.Intn(6); i++ {
			f := mockFlavors[r.Intn(6)]
			c.fake = append(c.fake, Server{
				Region: region, ID: fmt.Sprintf("%08x-mock-%04x", r.Uint32(), r.Intn(65536)),
				Name: fmt.Sprintf("%s-%d", names[r.Intn(len(names))], i+1), Status: statuses[r.Intn(len(statuses))],
				FlavorID: f.ID, FlavorName: f.Name, VCPUs: f.VCPUs, RAM: f.RAM,
				IPs:     []string{fmt.Sprintf("203.0.113.%d", r.Intn(250)+2)},
				Created: time.Now().Add(-time.Duration(r.Intn(900)) * time.Hour),
			})
		}
	}
	return c
}

// mockTick makes the fake cloud alive: builds finish, reboots end.
func (c *Cloud) mockTick() {
	for i := range c.fake {
		switch c.fake[i].Status {
		case "BUILD", "REBOOT", "HARD_REBOOT":
			if rand.Intn(3) == 0 {
				c.fake[i].Status = "ACTIVE"
			}
		}
	}
}

// Silly French names, shared by several days.
func FrenchName(r *rand.Rand) string {
	nouns := []string{"raclette", "baguette", "tartiflette", "croissant", "fromage", "serveur", "pastis", "cassoulet", "camembert", "chouquette", "escargot", "beret"}
	adjs := []string{"enervee", "fatigue", "du-dimanche", "qui-fume", "pas-sage", "en-greve", "mal-reveille", "de-prod", "rebelle", "en-retard", "philosophe", "dore"}
	return strings.Join([]string{nouns[r.Intn(len(nouns))], adjs[r.Intn(len(adjs))], fmt.Sprint(r.Intn(100))}, "-")
}
