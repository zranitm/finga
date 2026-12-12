package configload_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"finga/pkg/configload"
)

// schema has one field of every kind the loader must handle.
type schema struct {
	Server server                   `mapstructure:"server"`
	Tags   []string                 `mapstructure:"tags"`
	Limits map[string]time.Duration `mapstructure:"limits"`
	Peers  map[string]peer          `mapstructure:"peers" validate:"dive"`
	Shared shared                   `mapstructure:"shared" envprefix:"SHARED"`
	Token  string                   `mapstructure:"token" envprefix:"API_TOKEN"`
}

type server struct {
	Name    string        `mapstructure:"name"`
	Addr    string        `mapstructure:"addr" validate:"required"`
	Port    int           `mapstructure:"port" validate:"min=1,max=65535"`
	Timeout time.Duration `mapstructure:"timeout" validate:"gt=0"`
	Debug   bool          `mapstructure:"debug"`
	Origin  string        `mapstructure:"origin" validate:"omitempty,url"`
}

type peer struct {
	BaseURL string        `mapstructure:"base_url" validate:"required,url"`
	Timeout time.Duration `mapstructure:"timeout"`
}

type shared struct {
	Token string `mapstructure:"token"`
}

const reservedPort = 9999

var errReservedPort = errors.New("port 9999 is reserved")

// Validate is the cross-field rule no tag can express.
func (s *schema) Validate() error {
	if s.Server.Port == reservedPort {
		return errReservedPort
	}
	return nil
}

const prefix = "APP"

// baseYAML omits server.origin, for the environment-only case.
const baseYAML = `
server:
  name: svc
  addr: ":8080"
  port: 8080
  timeout: 3s
  debug: false
tags: [a, b]
limits:
  read: 1s
peers:
  sales:
    base_url: http://sales:8081
    timeout: 2s
shared:
  token: from-yaml
token: leaf-from-yaml
`

func base() schema {
	return schema{
		Server: server{Name: "svc", Addr: ":8080", Port: 8080, Timeout: 3 * time.Second},
		Tags:   []string{"a", "b"},
		Limits: map[string]time.Duration{"read": time.Second},
		Peers:  map[string]peer{"sales": {BaseURL: "http://sales:8081", Timeout: 2 * time.Second}},
		Shared: shared{Token: "from-yaml"},
		Token:  "leaf-from-yaml",
	}
}

func TestLoadReadsEachSchema(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string // empty means baseYAML
		env     map[string]string
		strict  bool
		mutate  func(*schema) // the expected differences from base()
		wantErr bool
		errIs   error
		errHas  []string
		errNot  []string
	}{
		{
			name: "yaml_only",
		},
		{
			name: "env_overrides_yaml",
			env:  map[string]string{"APP_SERVER_ADDR": ":9090"},
			mutate: func(s *schema) {
				s.Server.Addr = ":9090"
			},
		},
		{
			name: "env_sets_key_the_yaml_omits",
			env:  map[string]string{"APP_SERVER_ORIGIN": "http://ui.local"},
			mutate: func(s *schema) {
				s.Server.Origin = "http://ui.local"
			},
		},
		{
			name: "empty_env_blanks_value",
			env:  map[string]string{"APP_SERVER_NAME": ""},
			mutate: func(s *schema) {
				s.Server.Name = ""
			},
		},
		{
			name: "envprefix_on_struct_drops_service_prefix",
			env:  map[string]string{"SHARED_TOKEN": "from-env", "APP_SHARED_TOKEN": "ignored"},
			mutate: func(s *schema) {
				s.Shared.Token = "from-env"
			},
		},
		{
			name: "envprefix_on_field_is_the_exact_name",
			env:  map[string]string{"API_TOKEN": "leaf-env", "APP_TOKEN": "ignored"},
			mutate: func(s *schema) {
				s.Token = "leaf-env"
			},
		},
		{
			name: "duration_from_env",
			env:  map[string]string{"APP_SERVER_TIMEOUT": "1500ms"},
			mutate: func(s *schema) {
				s.Server.Timeout = 1500 * time.Millisecond
			},
		},
		{
			name: "bool_from_env",
			env:  map[string]string{"APP_SERVER_DEBUG": "true"},
			mutate: func(s *schema) {
				s.Server.Debug = true
			},
		},
		{
			name: "int_from_env",
			env:  map[string]string{"APP_SERVER_PORT": "8443"},
			mutate: func(s *schema) {
				s.Server.Port = 8443
			},
		},
		{
			name: "slice_from_env_comma_separated",
			env:  map[string]string{"APP_TAGS": "x,y,z"},
			mutate: func(s *schema) {
				s.Tags = []string{"x", "y", "z"}
			},
		},
		{
			name: "map_from_env_as_pairs",
			env:  map[string]string{"APP_LIMITS": "read=2s,write=4s"},
			mutate: func(s *schema) {
				s.Limits = map[string]time.Duration{"read": 2 * time.Second, "write": 4 * time.Second}
			},
		},
		{
			name: "map_from_env_as_json_replaces_the_map",
			env: map[string]string{
				"APP_PEERS": `{"svc":{"base_url":"http://localhost:8082","timeout":"1s"},"crm":{"base_url":"http://localhost:8083"}}`,
			},
			mutate: func(s *schema) {
				s.Peers = map[string]peer{
					"svc": {BaseURL: "http://localhost:8082", Timeout: time.Second},
					"crm": {BaseURL: "http://localhost:8083"},
				}
			},
		},
		{
			name:    "strict_rejects_unknown_key",
			yaml:    baseYAML + "serverr:\n  addr: typo\n",
			strict:  true,
			wantErr: true,
			errHas:  []string{"serverr"},
		},
		{
			name: "lenient_ignores_unknown_key",
			yaml: baseYAML + "serverr:\n  addr: typo\n",
		},
		{
			name:    "tag_error_names_the_yaml_key",
			yaml:    strings.Replace(baseYAML, "port: 8080", "port: 0", 1),
			wantErr: true,
			errHas:  []string{"server.port"},
			errNot:  []string{"Server.Port"},
		},
		{
			name:    "tag_error_never_echoes_the_value",
			yaml:    strings.Replace(baseYAML, "  name: svc\n", "  name: svc\n  origin: hunter2 is not a url\n", 1),
			wantErr: true,
			errHas:  []string{"server.origin"},
			errNot:  []string{"hunter2"},
		},
		{
			name:    "nested_map_tag_error_names_the_entry",
			yaml:    strings.Replace(baseYAML, "base_url: http://sales:8081", "base_url: s3cret", 1),
			wantErr: true,
			errHas:  []string{"peers.sales.base_url"},
			errNot:  []string{"s3cret"},
		},
		{
			name:    "missing_required_key",
			yaml:    strings.Replace(baseYAML, "  addr: \":8080\"\n", "", 1),
			wantErr: true,
			errHas:  []string{"server.addr"},
		},
		{
			name:    "validate_method_error_is_wrapped",
			yaml:    strings.Replace(baseYAML, "port: 8080", "port: 9999", 1),
			wantErr: true,
			errIs:   errReservedPort,
		},
		{
			name:    "a_bare_number_is_no_duration",
			yaml:    strings.Replace(baseYAML, "timeout: 3s", "timeout: 30", 1),
			wantErr: true,
			errHas:  []string{"server.timeout", "unit"},
		},
		{
			name:    "a_bare_zero_is_no_duration",
			yaml:    strings.Replace(baseYAML, "read: 1s", "read: 0", 1),
			wantErr: true,
			errHas:  []string{"limits", "unit"},
		},
		{
			name:    "a_bare_number_from_env_is_no_duration",
			env:     map[string]string{"APP_SERVER_TIMEOUT": "30"},
			wantErr: true,
			errHas:  []string{"server.timeout", "unit"},
		},
		{
			name:    "invalid_yaml",
			yaml:    "server: [",
			wantErr: true,
		},
		{
			name:    "yaml_type_mismatch_names_the_key",
			yaml:    strings.Replace(baseYAML, "port: 8080", "port: eighty", 1),
			wantErr: true,
			errHas:  []string{"server.port"},
		},
		{
			name:    "env_type_mismatch_names_the_key",
			env:     map[string]string{"APP_SERVER_PORT": "eighty"},
			wantErr: true,
			errHas:  []string{"server.port"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			yaml := tt.yaml
			if yaml == "" {
				yaml = baseYAML
			}
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := configload.Load[schema](configload.Options{Path: path, EnvPrefix: prefix, Strict: tt.strict})
			if tt.wantErr {
				checkErr(t, err, tt.errIs, tt.errHas, tt.errNot)
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			want := base()
			if tt.mutate != nil {
				tt.mutate(&want)
			}
			if !reflect.DeepEqual(*got, want) {
				t.Errorf("Load() = %+v\nwant %+v", *got, want)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		write   bool // create the file first
		wantErr bool
	}{
		{name: "reads_the_file", write: true},
		{name: "missing_file_is_an_error", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if tt.write {
				writeFile(t, path, baseYAML)
			}
			got, err := configload.Load[schema](configload.Options{Path: path, EnvPrefix: prefix, Strict: true})
			if tt.wantErr {
				checkErr(t, err, nil, []string{filepath.Base(path)}, nil)
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if want := base(); !reflect.DeepEqual(*got, want) {
				t.Errorf("Load() = %+v\nwant %+v", *got, want)
			}
		})
	}
}

func TestResolvePath(t *testing.T) {
	tests := []struct {
		name       string
		configPath string // CONFIG_PATH; empty means unset
		files      []string
		want       string // relative to dir, unless configPath is set
	}{
		{
			name:       "config_path_wins",
			configPath: filepath.Join("elsewhere", "custom.yaml"),
			files:      []string{"config.local.yaml", "config.yaml"},
			want:       filepath.Join("elsewhere", "custom.yaml"),
		},
		{
			name:  "local_file_preferred",
			files: []string{"config.local.yaml", "config.yaml"},
			want:  "config.local.yaml",
		},
		{
			name:  "committed_defaults_otherwise",
			files: []string{"config.yaml"},
			want:  "config.yaml",
		},
		{
			name: "defaults_even_when_absent",
			want: "config.yaml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CONFIG_PATH", tt.configPath)
			dir := t.TempDir()
			for _, f := range tt.files {
				writeFile(t, filepath.Join(dir, f), "")
			}
			want := tt.want
			if tt.configPath == "" {
				want = filepath.Join(dir, want)
			}
			if got := configload.ResolvePath(dir); got != want {
				t.Errorf("ResolvePath() = %q, want %q", got, want)
			}
		})
	}
}

func checkErr(t *testing.T, err, is error, has, not []string) {
	t.Helper()
	if err == nil {
		t.Fatal("error = nil, want an error")
	}
	if is != nil && !errors.Is(err, is) {
		t.Errorf("error = %v, want errors.Is %v", err, is)
	}
	for _, s := range has {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error %q does not mention %q", err, s)
		}
	}
	for _, s := range not {
		if strings.Contains(err.Error(), s) {
			t.Errorf("error %q echoes %q", err, s)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A variable under the prefix that overrides no key is listed, a renamed key's default name included; the rest are not.
func TestUnknownEnvListsTheVariablesNoKeyReads(t *testing.T) {
	for name, value := range map[string]string{
		"APP_SERVER_PORT":  "8081", // a key
		"APP_PEERS":        "",     // a map, read whole
		"API_TOKEN":        "t",    // a key under its own name
		"APP_SERVER_PORTT": "8081", // a typo
		"APP_COLOUR":       "blue",
		"APP_SHARED_TOKEN": "t", // shared reads SHARED_TOKEN
		"OTHER_THING":      "x", // outside the prefix
	} {
		t.Setenv(name, value)
	}
	want := []string{"APP_COLOUR", "APP_SERVER_PORTT", "APP_SHARED_TOKEN"}
	if got := configload.UnknownEnv[schema](prefix); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
