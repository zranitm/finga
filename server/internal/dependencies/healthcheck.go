package dependencies

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"finga/config"
)

const healthcheckTimeout = 3 * time.Second

// healthcheckArg makes the binary probe its running service instead of serving, as a distroless image has no probe tool.
const healthcheckArg = "-healthcheck"

// healthcheck probes the readiness of the game beside it, at the ops address (a wildcard host dials as this one); 0 means it serves.
func healthcheck(ctx context.Context, stderr io.Writer) int {
	cfg, err := config.Load[config.Config](config.Dir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, serviceName+": invalid configuration:", err)
		return 1
	}
	if err := checkReady(ctx, cfg.Ops.Addr); err != nil {
		_, _ = fmt.Fprintln(stderr, serviceName+": unhealthy:", err)
		return 1
	}
	return 0
}

func checkReady(ctx context.Context, addr string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/readyz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("/readyz answered %s", res.Status)
	}
	return nil
}
