package pkg

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/nikhilsbhat/helm-drift/pkg/deviation"
	drifterrors "github.com/nikhilsbhat/helm-drift/pkg/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"
)

const ignoreExtraKeysAnnotation = "helm-drift.io/ignore-extra-keys"

func (drift *Drift) readExtraKeys(resource *deviation.Deviation, namespace string) ([]string, error) {
	if resource.APIVersion != "v1" || (resource.Kind != "Secret" && resource.Kind != "ConfigMap") {
		return nil, nil
	}

	manifest, err := os.ReadFile(resource.ManifestPath)
	if err != nil {
		return nil, err
	}

	desired := &unstructured.Unstructured{}
	if err := yaml.Unmarshal(manifest, desired); err != nil {
		return nil, &drifterrors.DriftError{Message: fmt.Sprintf("cannot decode manifest for %s %s/%s", resource.Kind, namespace, resource.Resource)}
	}

	desired.SetNamespace(namespace)

	client, err := drift.getKubeClient()
	if err != nil {
		return nil, err
	}

	var live runtime.Object

	if resource.Kind == "Secret" {
		live, err = client.CoreV1().Secrets(namespace).Get(context.Background(), resource.Resource, metav1.GetOptions{})
	} else {
		live, err = client.CoreV1().ConfigMaps(namespace).Get(context.Background(), resource.Resource, metav1.GetOptions{})
	}

	if apierrors.IsNotFound(err) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read live %s %s/%s for extra-key check: %w", resource.Kind, namespace, resource.Resource, err)
	}

	content, err := runtime.DefaultUnstructuredConverter.ToUnstructured(live)
	if err != nil {
		return nil, err
	}

	return findExtraDataKeys(desired, &unstructured.Unstructured{Object: content}, drift.ShowSecrets)
}

func findExtraDataKeys(declared, live runtime.Object, showSecrets bool) ([]string, error) {
	desired, desiredOK := declared.(*unstructured.Unstructured)
	if !desiredOK {
		return nil, nil
	}

	current, currentOK := live.(runtime.Unstructured)
	if !currentOK {
		return nil, nil
	}

	kind := desired.GetObjectKind().GroupVersionKind()
	if kind.Group != "" || kind.Version != "v1" || (kind.Kind != "Secret" && kind.Kind != "ConfigMap") {
		return nil, nil
	}

	var ignored []string

	if annotation := desired.GetAnnotations()[ignoreExtraKeysAnnotation]; annotation != "" {
		if err := json.Unmarshal([]byte(annotation), &ignored); err != nil {
			return nil, &drifterrors.DriftError{Message: fmt.Sprintf("%s annotation on %s %s must be a JSON array of key paths",
				ignoreExtraKeysAnnotation, kind.Kind, desired.GetName())}
		}
	}

	findings := extraKeyFindings(desired, current, ignored, kind.Kind != "Secret" || showSecrets)
	slices.Sort(findings)

	return findings, nil
}

func extraKeyFindings(desired *unstructured.Unstructured, live runtime.Unstructured, ignored []string, showValues bool) []string {
	kind := desired.GetObjectKind().GroupVersionKind().Kind
	fields := []string{"data", "binaryData"}
	stringData, _ := desired.Object["stringData"].(map[string]any)

	if kind == "ConfigMap" {
		stringData = nil
	} else {
		fields = fields[:1]
	}

	name := desired.GetName()
	if namespace := desired.GetNamespace(); namespace != "" {
		name = namespace + "/" + name
	}

	var findings []string

	for _, field := range fields {
		liveKeys, _ := live.UnstructuredContent()[field].(map[string]any)
		declaredKeys, _ := desired.Object[field].(map[string]any)

		for key, value := range liveKeys {
			_, declared := declaredKeys[key]
			_, declaredAsString := stringData[key]
			path := fmt.Sprintf(".%s[%q]", field, key)

			if declared || declaredAsString || slices.Contains(ignored, path) {
				continue
			}

			display := "***"
			if showValues {
				display = fmt.Sprintf("%q", value)
			}

			findings = append(findings, fmt.Sprintf("Unexpected live key in %s %s: %s = %s", kind, name, path, display))
		}
	}

	return findings
}

func appendExtraKeyFindings(output string, changed bool, findings []string) (string, bool) {
	if len(findings) == 0 {
		return output, changed
	}

	if output != "" && !strings.HasSuffix(output, "\n") {
		output += "\n"
	}

	return output + strings.Join(findings, "\n") + "\n", true
}
