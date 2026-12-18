package pkg

import (
	"fmt"
	"strings"
	"sync"

	"github.com/nikhilsbhat/helm-drift/pkg/command"
	"github.com/nikhilsbhat/helm-drift/pkg/deviation"
	"github.com/nikhilsbhat/helm-drift/pkg/errors"
)

const (
	DiffBackendKubectl = "kubectl"
	DiffBackendGo      = "go"
)

func (drift *Drift) ValidateDiffBackend() error {
	switch drift.DiffBackend {
	case "", DiffBackendKubectl, DiffBackendGo:
		return nil
	default:
		return &errors.PreValidationError{Message: fmt.Sprintf("invalid diff backend %q: use kubectl or go", drift.DiffBackend)}
	}
}

func (drift *Drift) Diff(renderedManifests *deviation.DriftedRelease) (*deviation.DriftedRelease, error) {
	if err := drift.ValidateDiffBackend(); err != nil {
		return nil, err
	}

	var (
		waitGroup sync.WaitGroup
		errChan   = make(chan error, len(renderedManifests.Deviations))
		diffs     = make([]*deviation.Deviation, len(renderedManifests.Deviations))
		sem       = make(chan struct{}, func() int {
			if drift.Limit != 0 {
				return drift.Limit
			}

			return len(renderedManifests.Deviations)
		}())
	)

	if drift.Limit != 0 {
		drift.log.Infof(
			"limit on concurrency is set to '%d', so batching diff operations", drift.Limit,
		)
	}

	waitGroup.Add(len(renderedManifests.Deviations))

	go func() {
		waitGroup.Wait()
		close(errChan)
	}()

	handleError := func(err error) {
		if err != nil {
			drift.log.Error(err)

			errChan <- err
		}
	}

	for index, dvn := range renderedManifests.Deviations {
		sem <- struct{}{}

		go func(index int, dvn *deviation.Deviation) {
			defer waitGroup.Done()
			defer func() { <-sem }()

			manifestPath := dvn.ManifestPath

			drift.log.Debugf("calculating diff for %s", manifestPath)

			nameSpace := drift.setNameSpace(renderedManifests, dvn)
			drift.log.Debugf("setting namespace to %s", nameSpace)

			isManagedByHPA, err := drift.IsManagedByHPA(dvn.Resource, dvn.Kind, nameSpace)
			if err != nil {
				handleError(err)

				return
			}

			dft, err := drift.diffManifest(dvn, nameSpace)
			if err != nil {
				handleError(err)

				return
			}

			if !isManagedByHPA {
				diffs[index] = dft

				return
			}

			hasOnlyChangesScaledByHpa, err := drift.HasOnlyChangesScaledByHpa(dft.Deviations)
			if err != nil {
				handleError(err)

				return
			}

			if !dft.HasDrift || hasOnlyChangesScaledByHpa && drift.IgnoreHPAChanges {
				dft.HasDrift = false
				dft.Deviations = ""
			}

			diffs[index] = dft
		}(index, dvn)
	}

	if diffErrors := collectErrors(errChan); len(diffErrors) != 0 {
		return nil, &errors.DriftError{Message: fmt.Sprintf("calculating diff errored with: %s", strings.Join(diffErrors, "\n"))}
	}

	renderedManifests.Deviations = diffs
	diffResults := deviation.Deviations(diffs)
	renderedManifests.HasDrift = diffResults.Status() == deviation.Failed

	drift.log.Debugf("ran diffs for all manifests for release '%s' successfully", renderedManifests.Release)

	return renderedManifests, nil
}

func (drift *Drift) diffManifest(dvn *deviation.Deviation, namespace string) (*deviation.Deviation, error) {
	if drift.DiffBackend == DiffBackendGo {
		output, changed, err := drift.runGoDiff(dvn.ManifestPath, namespace)
		if err != nil {
			return nil, err
		}

		dvn.Deviations = output
		dvn.HasDrift = changed

		return dvn, nil
	}

	cmd := command.NewCommand("kubectl", drift.log)
	cmd.SetKubeDiffCmd(drift.kubeConfig, drift.kubeContext, namespace, drift.kubeDiffArgs(dvn.ManifestPath)...)

	result, err := cmd.RunKubeDiffCmd(dvn)
	if err != nil {
		return nil, err
	}

	findings, err := drift.readExtraKeys(dvn, namespace)
	if err != nil {
		return nil, err
	}

	result.Deviations, result.HasDrift = appendExtraKeyFindings(result.Deviations, result.HasDrift, findings)

	return result, nil
}

func (drift *Drift) kubeDiffArgs(manifestPath string) []string {
	args := []string{
		"--show-managed-fields=false",
		fmt.Sprintf("--concurrency=%d", drift.Concurrency),
		fmt.Sprintf("-f=%s", manifestPath),
	}
	if drift.ShowSecrets {
		args = append(args, "--show-secrets")
	}

	return args
}

func collectErrors(errChan <-chan error) []string {
	var collectedErrors []string

	for err := range errChan {
		if err != nil {
			collectedErrors = append(collectedErrors, err.Error())
		}
	}

	return collectedErrors
}

func (drift *Drift) setNameSpace(releaseNameSpace *deviation.DriftedRelease, manifestNameSpace *deviation.Deviation) string {
	if len(manifestNameSpace.NameSpace) != 0 {
		drift.log.Debugf("manifest is not deployed in a helm release's namespace, it is set to '%s'. "+
			"So considering this namespace for identifying drifts in manifest '%s'", manifestNameSpace.NameSpace, manifestNameSpace.TemplatePath)

		return manifestNameSpace.NameSpace
	}

	return releaseNameSpace.Namespace
}
