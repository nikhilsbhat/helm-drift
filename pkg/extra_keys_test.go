package pkg

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestExtraDataKeys(t *testing.T) {
	for _, test := range []struct {
		name, declared, live string
		want                 []string
	}{
		{
			name:     "Secret keys from data and stringData",
			declared: `{"apiVersion":"v1","kind":"Secret","data":{"known":"value"},"stringData":{"tls.key":"value"}}`,
			live:     `{"apiVersion":"v1","kind":"Secret","data":{"test.key":"hidden","tls.key":"hidden","known":"value","alpha":"hidden"}}`,
			want: []string{
				`Unexpected live key in Secret fixture: .data["alpha"] = ***`,
				`Unexpected live key in Secret fixture: .data["test.key"] = ***`,
			},
		},
		{
			name:     "ConfigMap text and binary keys",
			declared: `{"apiVersion":"v1","kind":"ConfigMap","data":{"known":"value"},"binaryData":{"known.bin":"value"}}`,
			live: `{"apiVersion":"v1","kind":"ConfigMap","data":{"extra":"hidden","known":"value"},
				"binaryData":{"extra.bin":"hidden","known.bin":"value"}}`,
			want: []string{
				`Unexpected live key in ConfigMap fixture: .binaryData["extra.bin"] = "hidden"`,
				`Unexpected live key in ConfigMap fixture: .data["extra"] = "hidden"`,
			},
		},
		{
			name:     "custom resource ignored",
			declared: `{"apiVersion":"example.com/v1","kind":"ConfigMap"}`,
			live:     `{"apiVersion":"example.com/v1","kind":"ConfigMap","data":{"extra":"hidden"}}`,
		},
		{
			name:     "missing object",
			declared: `{"apiVersion":"v1","kind":"Secret"}`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			declared := &unstructured.Unstructured{}
			require.NoError(t, declared.UnmarshalJSON([]byte(test.declared)))

			if test.live == "" {
				findings, err := findExtraDataKeys(declared, nil, false)
				require.NoError(t, err)
				assert.Empty(t, findings)

				return
			}

			live := &unstructured.Unstructured{}
			require.NoError(t, live.UnmarshalJSON([]byte(test.live)))
			declared.SetName("fixture")
			findings, err := findExtraDataKeys(declared, live, false)
			require.NoError(t, err)

			assert.Equal(t, test.want, findings)
		})
	}
}

func TestExtraKeyFindingsMarkUnchangedPreviewAsDrift(t *testing.T) {
	pair := objectDiff{name: "secret", live: "same", merged: "same"}
	output, changed, err := renderGoDiff([]objectDiff{pair})
	require.NoError(t, err)

	output, changed = appendExtraKeyFindings(output, changed, pair.extraKeys)
	assert.False(t, changed)
	assert.Empty(t, output)

	pair.extraKeys = []string{`Unexpected live key in Secret fixture: .data["username"] = ***`}
	output, changed = appendExtraKeyFindings(output, changed, pair.extraKeys)
	assert.True(t, changed)
	assert.Equal(t, "Unexpected live key in Secret fixture: .data[\"username\"] = ***\n", output)
}

func TestExtraSecretKeysUseOnlyDesiredExceptions(t *testing.T) {
	desired := &unstructured.Unstructured{}
	require.NoError(t, desired.UnmarshalJSON([]byte(`{"apiVersion":"v1","kind":"Secret",
		"metadata":{"name":"fixture","namespace":"test"},"type":"Opaque","data":{"password":"ZGVjb3k="}}`)))
	desired.SetAnnotations(map[string]string{ignoreExtraKeysAnnotation: `[".data[\"controller-key\"]"]`})

	live := desired.DeepCopy()
	live.SetAnnotations(map[string]string{ignoreExtraKeysAnnotation: `[".data[\"username\"]"]`})
	require.NoError(t, unstructured.SetNestedField(live.Object, "ZXhwZWN0ZWQ=", "data", "controller-key"))
	require.NoError(t, unstructured.SetNestedField(live.Object, "ZXh0cmE=", "data", "username"))

	masked, err := findExtraDataKeys(desired, live, false)
	require.NoError(t, err)
	assert.Equal(t, []string{`Unexpected live key in Secret test/fixture: .data["username"] = ***`}, masked)

	unmasked, err := findExtraDataKeys(desired, live, true)
	require.NoError(t, err)
	assert.Equal(t, []string{`Unexpected live key in Secret test/fixture: .data["username"] = "ZXh0cmE="`}, unmasked)

	desired.SetAnnotations(map[string]string{ignoreExtraKeysAnnotation: "not a JSON array"})
	_, err = findExtraDataKeys(desired, live, false)
	require.ErrorContains(t, err, ignoreExtraKeysAnnotation)
}
