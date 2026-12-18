package config_test

import (
	"reflect"
	"testing"

	"finga/cmd/tools/testers/config"
	fingaconfig "finga/config"
	"finga/pkg/configload"
)

func load() (*config.Config, error) {
	return configload.Load[config.Config](
		configload.Options{Path: "config.yaml", EnvPrefix: fingaconfig.EnvPrefix, Strict: true},
	)
}

func TestTheDefaultsLoad(t *testing.T) {
	cfg, err := load()
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		DataDir:  "data",
		Server:   "http://localhost:8080",
		Admin:    "http://localhost:9200",
		Password: "testers-only",
	}
	if !reflect.DeepEqual(*cfg, want) {
		t.Fatalf("got  %+v\nwant %+v", *cfg, want)
	}
}

func TestTheComposeNetworkOverridesTheAddresses(t *testing.T) {
	t.Setenv("FINGA_SERVER", "http://finga:8080")
	t.Setenv("FINGA_ADMIN", "http://finga:9200")
	cfg, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != "http://finga:8080" || cfg.Admin != "http://finga:9200" {
		t.Fatalf("got %+v", *cfg)
	}
}

func TestAPasswordFromTheEnvironmentReplacesTheCommittedOne(t *testing.T) {
	t.Setenv("FINGA_PASSWORD", "from-ssm-0123456789")
	cfg, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Password != "from-ssm-0123456789" {
		t.Fatalf("password %q, want the environment's", cfg.Password)
	}
}
