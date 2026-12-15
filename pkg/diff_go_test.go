package pkg

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nikhilsbhat/helm-drift/pkg/deviation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/cli-runtime/pkg/genericiooptions"
	"k8s.io/cli-runtime/pkg/resource"
	"k8s.io/client-go/rest/fake"
	"k8s.io/kubectl/pkg/cmd/apply"
	kubediff "k8s.io/kubectl/pkg/cmd/diff"
	"k8s.io/kubectl/pkg/scheme"
)

func TestGoDiffWithoutExecutables(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("KUBECTL_EXTERNAL_DIFF", "")

	drift := Drift{DiffBackend: DiffBackendGo}
	require.True(t, drift.ValidatePrerequisite())

	// A missing file after config loading proves the Go path was selected without spawning kubectl.
	t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "missing-config"))
	_, err := drift.diffManifest(&deviation.Deviation{ManifestPath: filepath.Join(t.TempDir(), "missing.yaml")}, "default")
	require.ErrorContains(t, err, "missing.yaml")
}

func TestGoDiffRendering(t *testing.T) {
	output, changed, err := renderGoDiff([]objectDiff{{name: "config", live: "a: one\n", merged: "a: one\n"}})
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Empty(t, output)

	output, changed, err = renderGoDiff([]objectDiff{{name: "config", live: "a: one\n", merged: "a: two\n"}})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Contains(t, output, "--- LIVE/config\n+++ MERGED/config\n")
	assert.Contains(t, output, "-a: one\n+a: two\n")

	output, changed, err = renderGoDiff([]objectDiff{{name: "new", merged: "a: one\n"}})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Contains(t, output, "@@ -0,0 +1 @@\n+a: one\n")
}

func TestGoDiffSecretMasking(t *testing.T) {
	secret := func(token string) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "v1", "kind": "Secret",
			"metadata": map[string]any{"name": "sample", "annotations": map[string]any{lastAppliedAnnotation: token}},
			"data":     map[string]any{"token": token},
		}}
	}

	for _, showSecrets := range []bool{false, true} {
		pair, err := prepareObjectDiff("secret", secret("old-token"), secret("new-token"), showSecrets)
		require.NoError(t, err)
		output, changed, err := renderGoDiff([]objectDiff{pair})
		require.NoError(t, err)
		require.True(t, changed)

		if showSecrets {
			assert.Contains(t, output, "old-token")
			assert.Contains(t, output, "new-token")
		} else {
			assert.NotContains(t, output, "old-token")
			assert.NotContains(t, output, "new-token")
			assert.Contains(t, output, "*** (before)")
			assert.Contains(t, output, "*** (after)")
		}
	}

	created, err := prepareObjectDiff("secret", nil, secret("new-token"), false)
	require.NoError(t, err)
	assert.Empty(t, created.live)
	assert.NotContains(t, created.merged, "new-token")
	assert.Contains(t, created.merged, "***")
}

func TestGoDiffCustomRenderer(t *testing.T) {
	script := filepath.Join(t.TempDir(), "custom-diff")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nprintf 'custom output\\n'\nexit 1\n"), 0o600))
	require.NoError(t, os.Chmod(script, 0o700))
	t.Setenv("KUBECTL_EXTERNAL_DIFF", script)

	output, changed, err := runCustomGoDiff([]objectDiff{{name: "config", live: "old", merged: "new"}})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "custom output\n", output)
}

func TestGoDiffPreviewUsesDryRun(t *testing.T) {
	for _, writeMethod := range []string{http.MethodPost, http.MethodPatch} {
		t.Run(writeMethod, func(t *testing.T) {
			const (
				live = `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"sample","namespace":"default","resourceVersion":"7"},
					"data":{"key":"old"}}`
				merged = `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"sample","namespace":"default"},"data":{"key":"new"}}`
			)

			local := &unstructured.Unstructured{}
			require.NoError(t, local.UnmarshalJSON([]byte(merged)))

			writes := 0
			client := &fake.RESTClient{
				GroupVersion:         schema.GroupVersion{Version: "v1"},
				VersionedAPIPath:     "/api/v1",
				NegotiatedSerializer: scheme.Codecs.WithoutConversion(),
				Client: fake.CreateHTTPClient(func(request *http.Request) (*http.Response, error) {
					status, body := http.StatusOK, live
					if request.Method != http.MethodGet {
						writes++
						assert.Equal(t, writeMethod, request.Method)
						assert.Equal(t, "All", request.URL.Query().Get("dryRun"))
						assert.Equal(t, apply.FieldManagerClientSideApply, request.URL.Query().Get("fieldManager"))
						body = merged
					} else if writeMethod == http.MethodPost {
						status = http.StatusNotFound
						body = `{"apiVersion":"v1","kind":"Status","status":"Failure","reason":"NotFound","code":404}`
					}

					return &http.Response{
						StatusCode: status,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(body)),
					}, nil
				}),
			}
			object := kubediff.InfoObject{
				LocalObj: local,
				Info: &resource.Info{
					Client: client, Namespace: "default", Name: "sample",
					Mapping: &meta.RESTMapping{
						Resource:         local.GroupVersionKind().GroupVersion().WithResource("configmaps"),
						GroupVersionKind: local.GroupVersionKind(), Scope: meta.RESTScopeNamespace,
					},
				},
				FieldManager: apply.FieldManagerClientSideApply,
				IOStreams:    genericiooptions.IOStreams{ErrOut: io.Discard},
			}

			result, err := previewObject(&object)
			require.NoError(t, err)
			assert.Equal(t, 1, writes)

			pair, err := prepareObjectDiff("sample", object.Live(), result, false)
			require.NoError(t, err)
			assert.Contains(t, pair.merged, "key: new")

			if writeMethod == http.MethodPost {
				assert.Empty(t, pair.live)
			} else {
				assert.Contains(t, pair.live, "key: old")
			}
		})
	}
}
