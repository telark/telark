package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	imagesclient "github.com/telark/telark/internal/api/clients/images"
	scannerclient "github.com/telark/telark/internal/api/clients/scanner"
	imagedata "github.com/telark/telark/internal/api/images"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/registry"
)

var lg = logger.GetLogger(constants.LoggerPrefixRegistryReader)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	kube, err := k8sclient.InitKubernetesClient()
	if err != nil || kube == nil {
		lg.Error(fmt.Sprintf(string(constants.WarnRegistryKubeClient), err))
		return
	}
	interval, gap := config.RegistryInterval(), config.RegistryDockerHubGap()
	lg.Info(fmt.Sprintf(string(constants.InfRegistryReaderStart), interval, gap))
	server := &http.Server{Addr: constants.RegistryHealthAddr, Handler: registry.Health(), ReadHeaderTimeout: constants.RegistryRequestTimeout}
	go func() {
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			lg.Warn(fmt.Sprintf(string(constants.WarnRegistryHealthServer), err))
		}
	}()
	settings := registry.Settings{
		Kube: kube, Hub: imagesclient.NewClient(), Transport: registry.NewTransport(), Logger: lg,
		Interval: interval, DockerHubGap: gap, PullInterval: constants.RegistryPullInterval,
	}
	if key := os.Getenv(imagedata.EnvScannerSigningKey); key != constants.EmptyString {
		settings.Scanner = scannerclient.New(scannerclient.URL(), key)
	}
	registry.New(settings).Run(ctx)
	shutdown, cancel := context.WithTimeout(context.Background(), constants.RegistryShutdownTimeout)
	defer cancel()
	_ = server.Shutdown(shutdown)
}
