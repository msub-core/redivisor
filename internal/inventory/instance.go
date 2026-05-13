// Package inventory owns the Redis instance catalog — the durable
// definition of every instance redivisor knows about, along with its
// credentials.
//
// Domain types live here. Persistence lives in Repository (see
// repository.go) and is intentionally narrow: callers go through the
// repository instead of poking at SQL directly.
package inventory

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Topology enumerates the Redis deployment shapes redivisor manages.
// Standalone ships in M1; Sentinel and Cluster wiring lands in M3.
type Topology string

const (
	TopologyStandalone Topology = "standalone"
	TopologySentinel   Topology = "sentinel"
	TopologyCluster    Topology = "cluster"
)

// Validate reports whether t is a known topology value.
func (t Topology) Validate() error {
	switch t {
	case TopologyStandalone, TopologySentinel, TopologyCluster:
		return nil
	default:
		return fmt.Errorf("inventory: unknown topology %q", t)
	}
}

// ConnectConfig is the topology-specific connection configuration. It is
// stored as JSON in the instances.config_json column and decoded back
// into the right concrete type based on the row's topology.
type ConnectConfig interface {
	topology() Topology
	validate() error
}

// StandaloneConfig configures a single-node Redis connection.
type StandaloneConfig struct {
	Addr string `json:"addr"`
	DB   int    `json:"db,omitempty"`
}

func (StandaloneConfig) topology() Topology { return TopologyStandalone }
func (c StandaloneConfig) validate() error {
	if c.Addr == "" {
		return errors.New("standalone config: addr is required")
	}
	if c.DB < 0 {
		return errors.New("standalone config: db must be >= 0")
	}
	return nil
}

// SentinelConfig configures a Sentinel-supervised connection. Wired up
// for storage in M1; the redisx client implementation arrives in M3.
type SentinelConfig struct {
	MasterName string   `json:"master_name"`
	Sentinels  []string `json:"sentinels"`
	DB         int      `json:"db,omitempty"`
}

func (SentinelConfig) topology() Topology { return TopologySentinel }
func (c SentinelConfig) validate() error {
	if c.MasterName == "" {
		return errors.New("sentinel config: master_name is required")
	}
	if len(c.Sentinels) == 0 {
		return errors.New("sentinel config: at least one sentinel is required")
	}
	if c.DB < 0 {
		return errors.New("sentinel config: db must be >= 0")
	}
	return nil
}

// ClusterConfig configures a Redis Cluster connection.
type ClusterConfig struct {
	Seeds    []string `json:"seeds"`
	ReadOnly bool     `json:"read_only,omitempty"`
}

func (ClusterConfig) topology() Topology { return TopologyCluster }
func (c ClusterConfig) validate() error {
	if len(c.Seeds) == 0 {
		return errors.New("cluster config: at least one seed is required")
	}
	return nil
}

// Instance is the persistent definition of a Redis target.
type Instance struct {
	ID        string
	Name      string
	Topology  Topology
	Config    ConnectConfig
	Tags      []string
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

// Validate checks the instance is well-formed before persisting.
func (i *Instance) Validate() error {
	if i.Name == "" {
		return errors.New("instance: name is required")
	}
	if err := i.Topology.Validate(); err != nil {
		return err
	}
	if i.Config == nil {
		return errors.New("instance: config is required")
	}
	if i.Config.topology() != i.Topology {
		return fmt.Errorf("instance: topology %q does not match config topology %q",
			i.Topology, i.Config.topology())
	}
	return i.Config.validate()
}

// Credentials is the secret material required to authenticate to an
// instance. It is sealed by internal/crypto before being written to the
// instance_credentials table.
type Credentials struct {
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// IsEmpty reports whether the credentials carry any actual secret.
// Empty credentials are valid — Redis without auth still works.
func (c Credentials) IsEmpty() bool {
	return c.Username == "" && c.Password == ""
}

// MarshalConfig serialises a ConnectConfig to JSON.
func MarshalConfig(cfg ConnectConfig) ([]byte, error) {
	if cfg == nil {
		return nil, errors.New("inventory: nil config")
	}
	return json.Marshal(cfg)
}

// UnmarshalConfig decodes the JSON payload back into the topology-specific
// concrete type.
func UnmarshalConfig(topology Topology, data []byte) (ConnectConfig, error) {
	switch topology {
	case TopologyStandalone:
		var cfg StandaloneConfig
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("inventory: decode standalone config: %w", err)
		}
		return cfg, nil
	case TopologySentinel:
		var cfg SentinelConfig
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("inventory: decode sentinel config: %w", err)
		}
		return cfg, nil
	case TopologyCluster:
		var cfg ClusterConfig
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("inventory: decode cluster config: %w", err)
		}
		return cfg, nil
	default:
		return nil, fmt.Errorf("inventory: unknown topology %q", topology)
	}
}
