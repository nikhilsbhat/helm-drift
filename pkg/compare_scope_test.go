package pkg

import (
	"errors"
	"testing"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/cli-runtime/pkg/resource"
)

func TestComparisonScopeRequiresOptInAndRejectsForeignNamespaces(t *testing.T) {
	tests := []struct {
		name         string
		scope        meta.RESTScope
		namespace    string
		allow        bool
		wantError    bool
		clusterError bool
	}{
		{"namespaced", meta.RESTScopeNamespace, "release", false, false, false},
		{"cluster default", meta.RESTScopeRoot, "", false, true, true},
		{"cluster opt in", meta.RESTScopeRoot, "", true, false, false},
		{"foreign default", meta.RESTScopeNamespace, "foreign", false, true, false},
		{"foreign opt in", meta.RESTScopeNamespace, "foreign", true, true, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			info := &resource.Info{Name: "example", Namespace: test.namespace, Mapping: &meta.RESTMapping{Scope: test.scope, GroupVersionKind: schema.GroupVersionKind{Kind: "Example"}}}
			err := validateResourceScope(info, "release", CompareOptions{AllowClusterScoped: test.allow})
			if (err != nil) != test.wantError {
				t.Fatalf("error=%v", err)
			}
			if test.wantError {
				var scopeError *ResourceScopeError
				if !errors.As(err, &scopeError) || scopeError.ClusterScoped != test.clusterError {
					t.Fatalf("scope error=%v", err)
				}
			}
		})
	}
}
